package controller

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/setting/request_plugin_setting"
	apptypes "github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestRunFallbackRelayTriesConfiguredAttemptsUntilSuccess(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	insertFallbackRelayTestChannel(t, model.Channel{
		Id:     1,
		Type:   constant.ChannelTypeOpenAI,
		Key:    "sk-first",
		Status: common.ChannelStatusEnabled,
		Name:   "first",
		Models: "channel-model-a",
		Group:  "default",
	})
	insertFallbackRelayTestChannel(t, model.Channel{
		Id:     2,
		Type:   constant.ChannelTypeOpenAI,
		Key:    "sk-second",
		Status: common.ChannelStatusEnabled,
		Name:   "second",
		Models: "channel-model-b",
		Group:  "default",
	})
	require.NotNil(t, db)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"auto","messages":[{"role":"user","content":"ping"}]}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Set("group", "default")

	info := &relaycommon.RelayInfo{
		OriginModelName: "auto",
		TokenGroup:      "default",
		UsingGroup:      "default",
		StartTime:       time.Now(),
		Request: &dto.GeneralOpenAIRequest{
			Model: "auto",
			Messages: []dto.Message{
				{Role: "user", Content: "ping"},
			},
		},
	}
	fallbackModel := model_setting.FallbackModel{
		Name:    "auto",
		Enabled: true,
		Groups:  []string{"default"},
		Attempts: []model_setting.FallbackModelAttempt{
			{ChannelID: 1, Model: "channel-model-a"},
			{ChannelID: 2, Model: "channel-model-b"},
		},
	}

	var seen []string
	err := runFallbackRelay(ctx, info, fallbackModel, types.RelayFormatOpenAI, func(c *gin.Context, relayInfo *relaycommon.RelayInfo) *types.NewAPIError {
		seen = append(seen, fmt.Sprintf("%d:%s", c.GetInt("channel_id"), relayInfo.RouteModelName()))
		if len(seen) == 1 {
			return types.NewOpenAIError(errors.New("upstream failed"), types.ErrorCodeBadResponse, http.StatusInternalServerError)
		}
		return nil
	})

	require.Nil(t, err)
	require.Equal(t, []string{"1:channel-model-a", "2:channel-model-b"}, seen)
	require.Equal(t, []string{"1", "2"}, ctx.GetStringSlice("use_channel"))
	require.Equal(t, "auto", info.PublicModelName())
	require.Equal(t, "channel-model-b", info.RouteModelName())
}

func TestRunFallbackRelaySendsRealOpenAIRequestsThroughConfiguredAttempts(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Log{}, &model.Token{}))
	service.InitHttpClient()

	originalMemoryCacheEnabled := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = false
	t.Cleanup(func() {
		common.MemoryCacheEnabled = originalMemoryCacheEnabled
	})

	requestsByChannel := map[int][]string{}
	firstServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		requestsByChannel[1] = append(requestsByChannel[1], string(body))
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"message":"first failed","type":"upstream_error","code":"bad_response"}}`))
	}))
	defer firstServer.Close()

	secondServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		requestsByChannel[2] = append(requestsByChannel[2], string(body))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "chatcmpl-fallback-test",
			"object": "chat.completion",
			"created": 1710000000,
			"model": "mapped-b",
			"choices": [{
				"index": 0,
				"message": {"role": "assistant", "content": "pong"},
				"finish_reason": "stop"
			}],
			"usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
		}`))
	}))
	defer secondServer.Close()

	mappingA := `{"channel-model-a":"mapped-a"}`
	mappingB := `{"channel-model-b":"mapped-b"}`
	insertFallbackRelayTestChannel(t, model.Channel{
		Id:           1,
		Type:         constant.ChannelTypeOpenAI,
		Key:          "sk-first",
		Status:       common.ChannelStatusEnabled,
		Name:         "first",
		Models:       "channel-model-a",
		Group:        "default",
		BaseURL:      &firstServer.URL,
		ModelMapping: &mappingA,
	})
	insertFallbackRelayTestChannel(t, model.Channel{
		Id:           2,
		Type:         constant.ChannelTypeOpenAI,
		Key:          "sk-second",
		Status:       common.ChannelStatusEnabled,
		Name:         "second",
		Models:       "channel-model-b",
		Group:        "default",
		BaseURL:      &secondServer.URL,
		ModelMapping: &mappingB,
	})

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"auto","messages":[{"role":"user","content":"ping"}]}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	common.SetContextKey(ctx, constant.ContextKeyRequestStartTime, time.Now())
	common.SetContextKey(ctx, constant.ContextKeyOriginalModel, "auto")
	common.SetContextKey(ctx, constant.ContextKeyUserId, 1001)
	common.SetContextKey(ctx, constant.ContextKeyTokenId, 2001)
	common.SetContextKey(ctx, constant.ContextKeyTokenGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyUsingGroup, "default")
	ctx.Set("token_name", "fallback-test")

	info := &relaycommon.RelayInfo{
		OriginModelName: "auto",
		TokenGroup:      "default",
		UsingGroup:      "default",
		UserGroup:       "default",
		UserId:          1001,
		TokenId:         2001,
		StartTime:       time.Now(),
		RelayMode:       relayconstant.RelayModeChatCompletions,
		RelayFormat:     types.RelayFormatOpenAI,
		PriceData: apptypes.PriceData{
			ModelRatio:      1,
			CompletionRatio: 1,
			CacheRatio:      1,
			GroupRatioInfo:  apptypes.GroupRatioInfo{GroupRatio: 1},
		},
		Request: &dto.GeneralOpenAIRequest{
			Model: "auto",
			Messages: []dto.Message{
				{Role: "user", Content: "ping"},
			},
		},
	}
	info.InitRequestConversionChain()
	fallbackModel := model_setting.FallbackModel{
		Name:    "auto",
		Enabled: true,
		Groups:  []string{"default"},
		Attempts: []model_setting.FallbackModelAttempt{
			{ChannelID: 1, Model: "channel-model-a"},
			{ChannelID: 2, Model: "channel-model-b"},
		},
	}

	err := runFallbackRelay(ctx, info, fallbackModel, types.RelayFormatOpenAI, func(c *gin.Context, relayInfo *relaycommon.RelayInfo) *types.NewAPIError {
		return relayFallbackAttempt(c, relayInfo, types.RelayFormatOpenAI)
	})

	require.Nil(t, err)
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Len(t, requestsByChannel[1], 1)
	require.Len(t, requestsByChannel[2], 1)
	require.Contains(t, requestsByChannel[1][0], `"model":"mapped-a"`)
	require.Contains(t, requestsByChannel[2][0], `"model":"mapped-b"`)
	require.Equal(t, []string{"1", "2"}, ctx.GetStringSlice("use_channel"))
}

func TestRelayUsesFallbackModelSelectedByDistributor(t *testing.T) {
	plugin, err := jsplugin.DefaultRegistry.Register(`
export const meta = {apiVersion: 1, key: "fallback-integration", name: "Fallback integration", version: "1.0.0", author: {name: "Test"}, models: ["channel-model"], relay: [{incoming_path: "/v1/chat/completions", upstream_path: "/v1/chat/completions", models: ["channel-model"]}]};
export function reply(ctx, res) {
  return {action: "continue", mask: res.outputs.map(output => ({index: output.index, start: 0, end: output.text.length}))};
}`, jsplugin.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { _ = jsplugin.DefaultRegistry.Unregister(plugin.Meta.Key) })
	savedInstances := map[string]string{}
	require.NoError(t, config.GlobalConfig.SaveToDB(func(key, value string) error {
		if key == request_plugin_setting.InstancesOption {
			savedInstances[key] = value
		}
		return nil
	}))
	require.NoError(t, config.GlobalConfig.LoadFromDB(map[string]string{request_plugin_setting.InstancesOption: `[{"id":"fallback-reply","name":"Fallback reply","plugin":"fallback-integration","enabled":true,"models":["auto"]}]`}))
	t.Cleanup(func() { require.NoError(t, config.GlobalConfig.LoadFromDB(savedInstances)) })

	for _, tc := range []struct {
		name              string
		channelType       int
		path              string
		skipDisabledRoute bool
	}{
		{"ordinary", constant.ChannelTypeOpenAI, "/v1/chat/completions", false},
		{"advanced custom", constant.ChannelTypeAdvancedCustom, "/v1/chat/completions", false},
		{"advanced playground", constant.ChannelTypeAdvancedCustom, "/pg/chat/completions", false},
		{"provider playground", constant.ChannelTypeTaskPlugin, "/pg/chat/completions", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := setupModelListControllerTestDB(t)
			require.NoError(t, db.AutoMigrate(&model.Log{}, &model.Token{}))
			require.NoError(t, db.Create(&model.User{Id: 1001, Username: "fallback-entry-user", Status: common.UserStatusEnabled, Group: "default", Quota: 1000}).Error)
			storedQuota, err := model.GetUserQuota(1001, true)
			require.NoError(t, err)
			require.Equal(t, 1000, storedQuota)
			service.InitHttpClient()
			originalMemoryCacheEnabled := common.MemoryCacheEnabled
			originalRetryTimes := common.RetryTimes
			common.MemoryCacheEnabled, common.RetryTimes = false, 1
			t.Cleanup(func() { common.MemoryCacheEnabled, common.RetryTimes = originalMemoryCacheEnabled, originalRetryTimes })
			originalModelRatios := ratio_setting.ModelRatio2JSONString()
			require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(`{"auto":0}`))
			t.Cleanup(func() { require.NoError(t, ratio_setting.UpdateModelRatioByJSONString(originalModelRatios)) })

			var upstreamBodies []string
			var upstreamKeys []string
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if !assert.NoError(t, err) {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				upstreamBodies = append(upstreamBodies, string(body))
				upstreamKeys = append(upstreamKeys, r.Header.Get("Authorization"))
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":"chatcmpl-fallback-entry-test","object":"chat.completion","created":1710000000,"model":"mapped-fallback","choices":[{"index":0,"message":{"role":"assistant","content":"pong"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
			}))
			defer upstream.Close()

			mapping := `{"channel-model":"mapped-fallback"}`
			settings, err := common.Marshal(dto.ChannelSettings{TaskPluginKey: plugin.Meta.Key, RequestPlugins: []string{"fallback-reply"}})
			require.NoError(t, err)
			settingJSON := string(settings)
			other, err := common.Marshal(dto.ChannelOtherSettings{AdvancedCustom: &dto.AdvancedCustomConfig{Routes: []dto.AdvancedCustomRoute{{IncomingPath: "/v1/chat/completions", UpstreamPath: "/v1/chat/completions", Models: []string{"channel-model"}}}}})
			require.NoError(t, err)
			channel := model.Channel{Id: 1, Type: tc.channelType, Key: "sk-fallback", Status: common.ChannelStatusEnabled, Name: "fallback", Models: "channel-model", Group: "default", BaseURL: &upstream.URL, ModelMapping: &mapping, Setting: &settingJSON, OtherSettings: string(other)}
			attempts := []model_setting.FallbackModelAttempt{{ChannelID: 1, Model: "channel-model"}}
			if tc.skipDisabledRoute {
				disabled := channel
				disabled.Key = "sk-disabled"
				disabled.OtherSettings = `{"plugin_routes":{"/v1/chat/completions|channel-model":false}}`
				insertFallbackRelayTestChannel(t, disabled)
				channel.Id = 2
				attempts = append(attempts, model_setting.FallbackModelAttempt{ChannelID: 2, Model: "channel-model"})
			}
			insertFallbackRelayTestChannel(t, channel)
			withFallbackModelSettingsForController(t, model_setting.FallbackModelSettings{Models: []model_setting.FallbackModel{{Name: "auto", Enabled: true, Groups: []string{"default"}, Attempts: attempts}}})

			router := gin.New()
			router.POST(tc.path, func(c *gin.Context) {
				common.SetContextKey(c, constant.ContextKeyUserId, 1001)
				common.SetContextKey(c, constant.ContextKeyTokenId, 2001)
				common.SetContextKey(c, constant.ContextKeyTokenUnlimited, true)
				common.SetContextKey(c, constant.ContextKeyTokenGroup, "default")
				common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
				common.SetContextKey(c, constant.ContextKeyUsingGroup, "default")
				common.SetContextKey(c, constant.ContextKeyUserSetting, dto.UserSetting{BillingPreference: "wallet_only"})
				c.Set("token_name", "fallback-entry-test")
			}, middleware.Distribute(), func(c *gin.Context) { Relay(c, types.RelayFormatOpenAI) })
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(`{"model":"auto","group":"default","messages":[{"role":"user","content":"ping"}]}`))
			request.Header.Set("Content-Type", "application/json")
			router.ServeHTTP(recorder, request)

			require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
			require.Len(t, upstreamBodies, 1)
			assert.Equal(t, []string{"Bearer sk-fallback"}, upstreamKeys, "disabled provider routes must be skipped")
			assert.Equal(t, "mapped-fallback", gjson.Get(upstreamBodies[0], "model").String())
			assert.Equal(t, "***", gjson.Get(recorder.Body.String(), "choices.0.message.content").String(), "fallback must not bypass channel-bound reply plugins")
		})
	}
}

func TestRunFallbackRelaySendsRealEmbeddingRequestsThroughConfiguredAttempts(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Log{}, &model.Token{}))
	service.InitHttpClient()

	originalMemoryCacheEnabled := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = false
	t.Cleanup(func() {
		common.MemoryCacheEnabled = originalMemoryCacheEnabled
	})

	requestsByChannel := map[int][]string{}
	firstServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/embeddings", r.URL.Path)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		requestsByChannel[1] = append(requestsByChannel[1], string(body))
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"message":"first embedding failed","type":"rate_limit","code":"rate_limit"}}`))
	}))
	defer firstServer.Close()

	secondServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/embeddings", r.URL.Path)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		requestsByChannel[2] = append(requestsByChannel[2], string(body))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"object": "list",
			"data": [{"object": "embedding", "index": 0, "embedding": [0.1, 0.2, 0.3]}],
			"model": "mapped-embedding-b",
			"usage": {"prompt_tokens": 3, "total_tokens": 3}
		}`))
	}))
	defer secondServer.Close()

	mappingA := `{"embedding-public-a":"mapped-embedding-a"}`
	mappingB := `{"embedding-public-b":"mapped-embedding-b"}`
	insertFallbackRelayTestChannel(t, model.Channel{
		Id:           1,
		Type:         constant.ChannelTypeOpenAI,
		Key:          "sk-first",
		Status:       common.ChannelStatusEnabled,
		Name:         "first",
		Models:       "embedding-public-a",
		Group:        "default",
		BaseURL:      &firstServer.URL,
		ModelMapping: &mappingA,
	})
	insertFallbackRelayTestChannel(t, model.Channel{
		Id:           2,
		Type:         constant.ChannelTypeOpenAI,
		Key:          "sk-second",
		Status:       common.ChannelStatusEnabled,
		Name:         "second",
		Models:       "embedding-public-b",
		Group:        "default",
		BaseURL:      &secondServer.URL,
		ModelMapping: &mappingB,
	})

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/embeddings", strings.NewReader(`{"model":"auto-embedding","input":"ping"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	common.SetContextKey(ctx, constant.ContextKeyRequestStartTime, time.Now())
	common.SetContextKey(ctx, constant.ContextKeyOriginalModel, "auto-embedding")
	common.SetContextKey(ctx, constant.ContextKeyUserId, 1001)
	common.SetContextKey(ctx, constant.ContextKeyTokenId, 2001)
	common.SetContextKey(ctx, constant.ContextKeyTokenGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyUserGroup, "default")
	common.SetContextKey(ctx, constant.ContextKeyUsingGroup, "default")
	ctx.Set("token_name", "fallback-test")

	info := &relaycommon.RelayInfo{
		OriginModelName: "auto-embedding",
		TokenGroup:      "default",
		UsingGroup:      "default",
		UserGroup:       "default",
		UserId:          1001,
		TokenId:         2001,
		StartTime:       time.Now(),
		RelayMode:       relayconstant.RelayModeEmbeddings,
		RelayFormat:     types.RelayFormatEmbedding,
		RequestURLPath:  "/v1/embeddings",
		PriceData: apptypes.PriceData{
			ModelRatio:      1,
			CompletionRatio: 1,
			CacheRatio:      1,
			GroupRatioInfo:  apptypes.GroupRatioInfo{GroupRatio: 1},
		},
		Request: &dto.EmbeddingRequest{
			Model: "auto-embedding",
			Input: "ping",
		},
	}
	info.InitRequestConversionChain()
	fallbackModel := model_setting.FallbackModel{
		Name:    "auto-embedding",
		Enabled: true,
		Groups:  []string{"default"},
		Attempts: []model_setting.FallbackModelAttempt{
			{ChannelID: 1, Model: "embedding-public-a"},
			{ChannelID: 2, Model: "embedding-public-b"},
		},
	}

	err := runFallbackRelay(ctx, info, fallbackModel, types.RelayFormatEmbedding, func(c *gin.Context, relayInfo *relaycommon.RelayInfo) *types.NewAPIError {
		return relayFallbackAttempt(c, relayInfo, types.RelayFormatEmbedding)
	})

	require.Nil(t, err)
	require.Equal(t, http.StatusOK, recorder.Code)
	require.Len(t, requestsByChannel[1], 1)
	require.Len(t, requestsByChannel[2], 1)
	require.Contains(t, requestsByChannel[1][0], `"model":"mapped-embedding-a"`)
	require.Contains(t, requestsByChannel[2][0], `"model":"mapped-embedding-b"`)
	var embeddingResponse struct {
		Object string `json:"object"`
		Data   []struct {
			Object string `json:"object"`
		} `json:"data"`
		Model string `json:"model"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &embeddingResponse))
	require.Equal(t, "list", embeddingResponse.Object)
	require.NotEmpty(t, embeddingResponse.Data)
	require.Equal(t, "embedding", embeddingResponse.Data[0].Object)
	require.Equal(t, "mapped-embedding-b", embeddingResponse.Model)
	require.Equal(t, []string{"1", "2"}, ctx.GetStringSlice("use_channel"))
}

func insertFallbackRelayTestChannel(t *testing.T, channel model.Channel) {
	t.Helper()
	require.NoError(t, model.DB.Create(&channel).Error)
	require.NoError(t, channel.AddAbilities(nil))
}
