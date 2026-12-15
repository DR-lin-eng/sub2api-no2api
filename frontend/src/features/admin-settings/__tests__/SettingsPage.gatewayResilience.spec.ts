import { beforeEach, describe, expect, it } from "vitest";
import { flushPromises } from "@vue/test-utils";
import {
  forceDisableCodexSimulationSettings,
  getCodexSimulationSettings,
  getGlobalTempUnschedulableSettings,
  getOAuth401CleanupSettings,
  getOpenAIImagesOAuthUnavailableCooldownSettings,
  getRateLimit429CooldownSettings,
  getUpstreamBillingProbeSettings,
  mountView,
  resetSettingsPageMocks,
  showError,
  showSuccess,
  syncCodexTurnStates,
  updateCodexSimulationSettings,
  updateGlobalTempUnschedulableSettings,
  updateOAuth401CleanupSettings,
  updateOpenAIImagesOAuthUnavailableCooldownSettings,
  updateOllamaCloudUsageSettings,
  updateRateLimit429CooldownSettings,
  updateSettings,
  updateStreamTimeoutSettings,
  updateUpstreamBillingProbeSettings,
} from "./helpers/settingsPageTestHarness";
import { openGatewayTab } from "./helpers/settingsPageTestFixtures";

describe("admin SettingsView gateway resilience, probes, and scheduler controls", () => {
  beforeEach(() => {
    resetSettingsPageMocks();
  });

  it("loads and saves the global temporary scheduling pause switch", async () => {
    getGlobalTempUnschedulableSettings.mockResolvedValueOnce({ enabled: false });
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const card = wrapper
      .findAll(".card")
      .find((node) =>
        node.text().includes("admin.settings.globalTempUnschedulable.title"),
      );
    expect(card).toBeDefined();

    const toggle = card!.find('input[type="checkbox"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(false);
    await toggle.setValue(true);

    const saveButton = card!
      .findAll("button")
      .find((node) => node.text().includes("common.save"));
    expect(saveButton).toBeDefined();
    await saveButton?.trigger("click");
    await flushPromises();

    expect(updateGlobalTempUnschedulableSettings).toHaveBeenCalledWith({
      enabled: true,
    });
  });
  it("loads and saves live quota confirmation for the OAuth failure circuit", async () => {
    getRateLimit429CooldownSettings.mockResolvedValueOnce({
      enabled: true,
      cooldown_seconds: 5,
      auto_disable_enabled: true,
      auto_disable_threshold: 4,
      auto_disable_quota_check_enabled: false,
      auto_enable_after_quota_reset_enabled: false,
      auto_enable_when_quota_available_enabled: false,
    });
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const card = wrapper
      .findAll(".card")
      .find((node) =>
        node.text().includes("admin.settings.rateLimit429Cooldown.title"),
      );
    expect(card).toBeDefined();

    const quotaToggle = card!.get(
      '[data-testid="oauth-failure-quota-check-toggle"]',
    );
    expect((quotaToggle.element as HTMLInputElement).checked).toBe(false);
    await quotaToggle.setValue(true);
    await card!.get('[data-testid="oauth-quota-reset-auto-enable-toggle"]').setValue(true);
    await card!.get('[data-testid="oauth-quota-query-auto-enable-toggle"]').setValue(true);

    const saveButton = card!
      .findAll("button")
      .find((node) => node.text().includes("common.save"));
    expect(saveButton).toBeDefined();
    await saveButton?.trigger("click");
    await flushPromises();

    expect(updateRateLimit429CooldownSettings).toHaveBeenCalledWith({
      enabled: true,
      cooldown_seconds: 5,
      auto_disable_enabled: true,
      auto_disable_threshold: 4,
      auto_disable_quota_check_enabled: true,
      auto_enable_after_quota_reset_enabled: true,
      auto_enable_when_quota_available_enabled: true,
    });
  });
  it("saves OAuth 401 automatic deletion from gateway resilience settings", async () => {
    getOAuth401CleanupSettings.mockResolvedValueOnce({ enabled: false });
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const card = wrapper
      .findAll(".card")
      .find((node) => node.text().includes("admin.settings.oauth401Cleanup.title"));
    expect(card).toBeDefined();
    await card!.get('[data-testid="oauth-401-auto-delete-toggle"]').setValue(true);
    const saveButton = card!
      .findAll("button")
      .find((node) => node.text().includes("common.save"));
    await saveButton?.trigger("click");
    await flushPromises();

    expect(confirm).toHaveBeenCalledWith("admin.settings.oauth401Cleanup.confirmEnable");
    expect(updateOAuth401CleanupSettings).toHaveBeenCalledWith({ enabled: true, revoke_same_workspace: false });
    confirm.mockRestore();
  });
  it("saves same-workspace revocation independently of OAuth account deletion", async () => {
    getOAuth401CleanupSettings.mockResolvedValueOnce({ enabled: false, revoke_same_workspace: true });
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);
    const card = wrapper.findAll(".card").find((node) => node.text().includes("admin.settings.oauth401Cleanup.title"));
    expect(card).toBeDefined();
    const toggle = card!.get('[data-testid="workspace-revocation-toggle"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(true);
    await toggle.setValue(false);
    await card!.findAll("button").find((node) => node.text().includes("common.save"))?.trigger("click");
    await flushPromises();
    expect(updateOAuth401CleanupSettings).toHaveBeenCalledWith({ enabled: false, revoke_same_workspace: false });
    await toggle.setValue(true);
    await card!.findAll("button").find((node) => node.text().includes("common.save"))?.trigger("click");
    await flushPromises();
    expect(updateOAuth401CleanupSettings).toHaveBeenLastCalledWith({ enabled: false, revoke_same_workspace: true });
    expect(confirm).not.toHaveBeenCalled();
    confirm.mockRestore();
  });
  it("keeps the caller roles when the server disables prewarm role rewriting", async () => {
    getCodexSimulationSettings.mockResolvedValueOnce({
      full_simulation_enabled: false,
      c_level_simulation_enabled: false,
      codex_prewarm_role_rewrite_disabled: true,
      continuation_mode: "off",
      state_ttl_seconds: 604800,
      identity_secret_configured: false,
    });
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);
    const toggle = wrapper.get('[data-testid="codex-prewarm-role-rewrite-toggle"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(false);
    await wrapper.get('[data-testid="codex-simulation-save"]').trigger("click");
    await flushPromises();
    expect(updateCodexSimulationSettings).toHaveBeenCalledWith(
      expect.objectContaining({ codex_prewarm_role_rewrite_disabled: true }),
    );
  });
  it("saves Codex A/B controls and restores original behavior", async () => {
    getCodexSimulationSettings.mockResolvedValueOnce({
      full_simulation_enabled: true,
      c_level_simulation_enabled: true,
      turn_state_replay_enabled: false,
      turn_state_auto_replay_enabled: false,
      turn_state_target_length: 292,
      turn_state_watch_models: ["gpt-5.6-codex"],
      turn_states: ["saved-state"],
      continuation_mode: "enforce",
      state_ttl_seconds: 604800,
      identity_secret_configured: true,
    });
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const card = wrapper
      .findAll(".card")
      .find((node) => node.text().includes("admin.settings.codexSimulation.title"));
    expect(card).toBeDefined();
    expect(card!.get('[data-testid="codex-simulation-secret-status"]').text()).toContain(
      "admin.settings.codexSimulation.secretConfigured",
    );

    await card!
      .get('[data-testid="codex-simulation-full-toggle"]')
      .setValue(false);
    await card!
      .get('[data-testid="codex-simulation-c-level-toggle"]')
      .setValue(false);
    await card!.get('[data-testid="codex-prewarm-force-toggle"]').setValue(true);
    const roleRewriteToggle = card!.get('[data-testid="codex-prewarm-role-rewrite-toggle"]');
    expect((roleRewriteToggle.element as HTMLInputElement).checked).toBe(true);
    await roleRewriteToggle.setValue(false);
    await card!.get('[data-testid="codex-turn-state-auto-replay-toggle"]').setValue(true);
    await card!.get('[data-testid="codex-turn-state-target-length"]').setValue("300");
    await card!.get('[data-testid="codex-turn-state-watch-models"]').setValue("gpt-5.6-codex\nGPT-5.5-CODEX");
    await card!.get('[data-testid="codex-turn-state-replay-toggle"]').setValue(true);
    await card!.get('[data-testid="codex-turn-states"]').setValue("state-a\nstate-b");
    await card!
      .get('[data-testid="codex-simulation-continuation-mode"]')
      .setValue("shadow");
    await card!.get('[data-testid="codex-simulation-state-ttl"]').setValue("3600");
    await card!.get('[data-testid="codex-simulation-save"]').trigger("click");
    await flushPromises();

    expect(updateCodexSimulationSettings).toHaveBeenLastCalledWith({
      full_simulation_enabled: false,
      c_level_simulation_enabled: false,
      experimental_transport_enabled: false,
      codex_prewarm_continuation_force_enabled: true,
      codex_prewarm_role_rewrite_disabled: true,
      turn_state_replay_enabled: true,
      turn_state_auto_replay_enabled: true,
      turn_state_proxy_probe_enabled: false,
      turn_state_probe_proxy_id: 0,
      turn_state_target_length: 300,
      turn_state_watch_models: ["gpt-5.6-codex", "gpt-5.5-codex"],
      turn_states: ["state-a", "state-b"],
      continuation_mode: "shadow",
      state_ttl_seconds: 3600,
    });

    await card!.get('[data-testid="codex-simulation-state-ttl"]').setValue("0");
    await card!.get('[data-testid="codex-simulation-restore"]').trigger("click");
    await flushPromises();

    expect(forceDisableCodexSimulationSettings).toHaveBeenCalledOnce();
    expect(
      (card!.get('[data-testid="codex-prewarm-force-toggle"]').element as HTMLInputElement).checked,
    ).toBe(false);
    expect(
      (card!.get('[data-testid="codex-turn-state-auto-replay-toggle"]').element as HTMLInputElement).checked,
    ).toBe(false);
    expect(
      card!.get('[data-testid="codex-simulation-effective-state"]').text(),
    ).toContain("admin.settings.codexSimulation.originalBehaviorActive");
  });
  it("rolls back Codex controls when restoring original behavior fails", async () => {
    getCodexSimulationSettings.mockResolvedValueOnce({
      full_simulation_enabled: true,
      continuation_mode: "enforce",
      state_ttl_seconds: 604800,
      identity_secret_configured: true,
    });
    forceDisableCodexSimulationSettings.mockRejectedValueOnce(
      new Error("restore failed"),
    );
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const card = wrapper
      .findAll(".card")
      .find((node) => node.text().includes("admin.settings.codexSimulation.title"));
    expect(card).toBeDefined();

    await card!.get('[data-testid="codex-simulation-restore"]').trigger("click");
    await flushPromises();

    expect(forceDisableCodexSimulationSettings).toHaveBeenCalledOnce();
    expect(
      (card!.get('[data-testid="codex-simulation-full-toggle"]')
        .element as HTMLInputElement).checked,
    ).toBe(true);
    expect(
      (card!.get('[data-testid="codex-simulation-continuation-mode"]')
        .element as HTMLSelectElement).value,
    ).toBe("enforce");
    expect(
      card!.get('[data-testid="codex-simulation-effective-state"]').text(),
    ).toContain("admin.settings.codexSimulation.experimentalEnabled");
    expect(showError).toHaveBeenCalled();
  });
  it("syncs quality Turn States into the gateway control form", async () => {
    syncCodexTurnStates.mockResolvedValueOnce({
      full_simulation_enabled: false,
      c_level_simulation_enabled: false,
      experimental_transport_enabled: false,
      codex_prewarm_continuation_force_enabled: false,
      turn_state_replay_enabled: false,
      turn_state_auto_replay_enabled: false,
      turn_state_target_length: 292,
      turn_state_watch_models: [],
      turn_states: ["captured-a", "captured-b"],
      continuation_mode: "off",
      state_ttl_seconds: 604800,
      identity_secret_configured: false,
    });
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const card = wrapper
      .findAll(".card")
      .find((node) => node.text().includes("admin.settings.codexSimulation.title"));
    await card!.get('[data-testid="codex-simulation-full-toggle"]').setValue(true);
    await card!.get('[data-testid="codex-turn-state-sync"]').trigger("click");
    await flushPromises();

    expect(syncCodexTurnStates).toHaveBeenCalledOnce();
    expect((card!.get('[data-testid="codex-turn-states"]').element as HTMLTextAreaElement).value)
      .toBe("captured-a\ncaptured-b");
    expect(
      (card!.get('[data-testid="codex-simulation-full-toggle"]').element as HTMLInputElement).checked,
    ).toBe(true);
    expect(showSuccess).toHaveBeenCalledWith(
      "admin.settings.codexSimulation.turnStateSyncSuccess",
    );
  });
  it("keeps unsaved manual Turn States when sync is clicked", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);
    const card = wrapper
      .findAll(".card")
      .find((node) => node.text().includes("admin.settings.codexSimulation.title"));

    await card!.get('[data-testid="codex-turn-states"]').setValue("unsaved-state");
    expect(card!.get('[data-testid="codex-turn-state-sync"]').attributes("disabled")).toBeDefined();
    expect(card!.get('[data-testid="codex-turn-state-unsaved"]').text()).toContain(
      "admin.settings.codexSimulation.turnStatesSaveBeforeSync",
    );
    await card!.get('[data-testid="codex-turn-state-sync"]').trigger("click");
    await flushPromises();

    expect(syncCodexTurnStates).not.toHaveBeenCalled();
    expect((card!.get('[data-testid="codex-turn-states"]').element as HTMLTextAreaElement).value)
      .toBe("unsaved-state");
  });
  it("keeps force restore available when Codex settings cannot be loaded", async () => {
    getCodexSimulationSettings.mockRejectedValueOnce(new Error("invalid row"));
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const card = wrapper
      .findAll(".card")
      .find((node) => node.text().includes("admin.settings.codexSimulation.title"));
    expect(card).toBeDefined();
    expect(card!.get('[data-testid="codex-simulation-load-failed"]').text()).toContain(
      "admin.settings.codexSimulation.loadFailedHint",
    );
    expect(
      card!.get('[data-testid="codex-simulation-effective-state"]').text(),
    ).toContain("admin.settings.codexSimulation.stateUnknown");
    expect(
      card!.get('[data-testid="codex-simulation-save"]').attributes("disabled"),
    ).toBeDefined();
    expect(
      card!.get('[data-testid="codex-simulation-restore"]').attributes("disabled"),
    ).toBeUndefined();

    await card!.get('[data-testid="codex-simulation-restore"]').trigger("click");
    await flushPromises();

    expect(forceDisableCodexSimulationSettings).toHaveBeenCalledOnce();
    expect(card!.find('[data-testid="codex-simulation-load-failed"]').exists()).toBe(
      false,
    );
    expect(
      card!.get('[data-testid="codex-simulation-effective-state"]').text(),
    ).toContain("admin.settings.codexSimulation.originalBehaviorActive");
  });
  it("disables LLM header timeout degradation independently", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const card = wrapper
      .findAll(".card")
      .find((node) => node.text().includes("admin.settings.streamTimeout.title"));
    expect(card).toBeDefined();

    expect((card!.get('[data-testid="openai-first-output-timeout"]').element as HTMLInputElement).value).toBe("90");
    expect((card!.get('[data-testid="openai-high-effort-first-output-timeout"]').element as HTMLInputElement).value).toBe("180");
    expect((card!.get('[data-testid="openai-stream-keepalive-interval"]').element as HTMLInputElement).value).toBe("10");

    const featureToggle = card!.findAll('input[type="checkbox"]')[0];
    expect((featureToggle!.element as HTMLInputElement).checked).toBe(true);
    expect(card!.find('input[type="number"][max="300"]').exists()).toBe(true);

    await featureToggle!.setValue(false);
    expect(card!.find('input[type="number"][max="300"]').exists()).toBe(false);

    const saveButton = card!
      .findAll("button")
      .find((node) => node.text().includes("common.save"));
    await saveButton?.trigger("click");
    await flushPromises();

    expect(updateStreamTimeoutSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        response_header_timeout_degradation_enabled: false,
        response_header_timeout_seconds: 20,
        openai_first_output_timeout_seconds: 90,
        openai_high_effort_first_output_timeout_seconds: 180,
        stream_keepalive_interval_seconds: 10,
      }),
    );
  });
  it("renders advanced scheduler copy as local experimental gateway policy", async () => {
    const wrapper = mountView();

    await flushPromises();
    await openGatewayTab(wrapper);

    expect(wrapper.text()).toContain("OpenAI 实验调度策略");
    expect(wrapper.text()).toContain(
      "默认关闭。开启后仅影响本网关在 OpenAI 账号间的实验性调度选择逻辑",
    );
    expect(wrapper.text()).not.toContain("OpenAI 高级调度器");
  });
  it("loads and saves upstream billing probe settings from the gateway tab", async () => {
    getUpstreamBillingProbeSettings.mockResolvedValueOnce({
      enabled: false,
      interval_minutes: 45,
    });

    const wrapper = mountView();

    await flushPromises();
    await openGatewayTab(wrapper);

    const card = wrapper.get('[data-testid="upstream-billing-probe-settings"]');
    expect(card.isVisible()).toBe(true);
    expect(card.text()).toContain("上游倍率自动探测");
    expect(
      (card.get('[data-testid="upstream-billing-probe-enabled"]').element as HTMLInputElement)
        .checked,
    ).toBe(false);
    expect(card.find('[data-testid="upstream-billing-probe-interval"]').exists()).toBe(false);

    await card.get('[data-testid="upstream-billing-probe-enabled"]').setValue(true);
    await card.get('[data-testid="upstream-billing-probe-interval"]').setValue(60);
    await card.get('[data-testid="upstream-billing-probe-save"]').trigger("click");
    await flushPromises();

    expect(updateUpstreamBillingProbeSettings).toHaveBeenCalledWith({
      enabled: true,
      interval_minutes: 60,
    });
    expect(showSuccess).toHaveBeenCalledWith("上游倍率自动探测设置已保存");
  });
  it("loads fail-safe-off Ollama Cloud usage refresh settings and saves an explicit opt-in", async () => {
    const wrapper = mountView();

    await flushPromises();
    await openGatewayTab(wrapper);

    const card = wrapper.get('[data-testid="ollama-cloud-usage-global-settings"]');
    expect(card.isVisible()).toBe(true);
    expect(
      (card.get('[data-testid="ollama-cloud-usage-global-enabled"]').element as HTMLInputElement)
        .checked,
    ).toBe(false);
    expect(card.find('[data-testid="ollama-cloud-usage-global-interval"]').exists()).toBe(false);

    await card.get('[data-testid="ollama-cloud-usage-global-enabled"]').setValue(true);
    await card.get('[data-testid="ollama-cloud-usage-global-debounce"]').setValue(3);
    await card.get('[data-testid="ollama-cloud-usage-global-interval"]').setValue(90);
    await card.get('[data-testid="ollama-cloud-usage-global-save"]').trigger("click");
    await flushPromises();

    expect(updateOllamaCloudUsageSettings).toHaveBeenCalledWith({
      enabled: true,
      interval_minutes: 90,
      debounce_minutes: 3,
    });
  });
  it("places and explains rate controls for both scheduling modes", async () => {
    const wrapper = mountView();

    await flushPromises();
    await openGatewayTab(wrapper);
    expect(
      wrapper.find('[data-testid="openai-oauth-scheduling-rate-multiplier"]').exists(),
    ).toBe(false);

    const lowRateToggle = wrapper.get('[data-testid="openai-low-rate-priority-toggle"]');
    const burstBalanceToggle = wrapper.get(
      '[data-testid="openai-content-session-burst-balance-toggle"]',
    );
    const sessionRateToggle = wrapper.get(
      '[data-testid="openai-session-id-rate-limit-toggle"]',
    );
    expect((sessionRateToggle.element as HTMLInputElement).checked).toBe(false);
    expect(wrapper.find('[data-testid="openai-session-id-rate-limit-per-minute"]').exists()).toBe(false);
    await sessionRateToggle.setValue(true);
    await wrapper.get('[data-testid="openai-session-id-rate-limit-per-minute"]').setValue("12");
    const oauthGatewayRateToggle = wrapper.get(
      '[data-testid="openai-oauth-gateway-rate-limit-toggle"]',
    );
    expect((oauthGatewayRateToggle.element as HTMLInputElement).checked).toBe(false);
    expect(wrapper.find('[data-testid="openai-oauth-gateway-rate-limit-rpm"]').exists()).toBe(false);
    await oauthGatewayRateToggle.setValue(true);
    await wrapper.get('[data-testid="openai-oauth-gateway-rate-limit-rpm"]').setValue("90");
    await wrapper.get('[data-testid="openai-oauth-gateway-rate-limit-burst"]').setValue("7");
    await wrapper.get('[data-testid="openai-request-integrity-observe-toggle"]').setValue(true);
    expect((burstBalanceToggle.element as HTMLInputElement).checked).toBe(false);
    await burstBalanceToggle.setValue(true);
    await lowRateToggle.setValue(true);
    const priorityModeText = wrapper.text();
    expect(priorityModeText).toContain("OpenAI OAuth 每账号限速");
    expect(priorityModeText).toContain("所有账号使用同一套配置，但每个 OAuth 账号拥有独立令牌桶");
    expect(priorityModeText).toContain(
      "同一分组同时包含 API Key 和 OAuth 账号时，OAuth 账号按此倍率与已探测的 API Key 计费倍率一起排序。",
    );
    expect(priorityModeText.indexOf("低倍率优先")).toBeLessThan(
      priorityModeText.indexOf("OAuth 调度参考倍率"),
    );
    expect(priorityModeText.indexOf("OAuth 调度参考倍率")).toBeLessThan(
      priorityModeText.indexOf("OpenAI 实验调度策略"),
    );

    const oauthRateInput = wrapper.get(
      '[data-testid="openai-oauth-scheduling-rate-multiplier"]',
    );
    await oauthRateInput.setValue("0.05");

    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        openai_low_upstream_rate_priority_enabled: true,
        openai_oauth_scheduling_rate_multiplier: 0.05,
        openai_content_session_burst_balance_enabled: true,
        openai_session_id_rate_limit_enabled: true,
        openai_session_id_rate_limit_per_minute: 12,
        openai_oauth_gateway_rate_limit_enabled: true,
        openai_oauth_gateway_rate_limit_rpm: 90,
        openai_oauth_gateway_rate_limit_burst: 7,
        openai_request_integrity_observe_enabled: true,
      }),
    );

    await wrapper
      .get('[data-testid="openai-advanced-scheduler-toggle"]')
      .setValue(true);
    expect(
      wrapper.find('[data-testid="openai-low-rate-priority-toggle"]').exists(),
    ).toBe(false);
    expect(
      wrapper.find('[data-testid="openai-oauth-scheduling-rate-multiplier"]').exists(),
    ).toBe(true);
    const weightedModeText = wrapper.text();
    expect(weightedModeText).toContain(
      "同一分组同时包含 API Key 和 OAuth 账号时，计算“计费倍率”得分时，OAuth 账号按此倍率参与计算。",
    );
    expect(weightedModeText).not.toContain(
      "OAuth 账号按此倍率与已探测的 API Key 计费倍率一起排序。",
    );
    expect(weightedModeText.indexOf("订阅优先")).toBeLessThan(
      weightedModeText.indexOf("OAuth 调度参考倍率"),
    );
    expect(weightedModeText.indexOf("OAuth 调度参考倍率")).toBeLessThan(
      weightedModeText.indexOf("调度权值覆盖"),
    );
    expect(weightedModeText).toContain("计费倍率");
  });
  it("expands and saves the global high-performance scheduler settings", async () => {
    const wrapper = mountView();

    await flushPromises();
    await openGatewayTab(wrapper);
    expect(wrapper.text()).toContain("实验高性能调度引擎");
    expect(wrapper.text()).toContain("当前使用旧版");
    expect(wrapper.text()).toContain("调度快19倍");
    expect(wrapper.text()).toContain("账号更新快90倍");
    expect(wrapper.find('[data-testid="scheduler-v2-candidate-limit"]').exists()).toBe(false);
    expect(wrapper.find('[data-testid="scheduler-v2-scan-limit"]').exists()).toBe(false);

    await wrapper.get('[data-testid="scheduler-v2-toggle"]').setValue(true);
    await flushPromises();
    expect(wrapper.text()).toContain("账号池不超过 100 建议 32");
    expect(wrapper.text()).toContain("超过半数账号经常不可用时建议 1,024");
    await wrapper.get('[data-testid="scheduler-v2-candidate-limit"]').setValue(32);
    await wrapper.get('[data-testid="scheduler-v2-scan-limit"]').setValue(128);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        scheduler_v2_enabled: true,
        scheduler_v2_candidate_limit: 32,
        scheduler_v2_scan_limit: 128,
      }),
    );
  });

  it("loads, validates 1-120 range, and saves OpenAI OAuth image cooldown settings", async () => {
    getOpenAIImagesOAuthUnavailableCooldownSettings.mockResolvedValueOnce({
      cooldown_minutes: 45,
    });
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const card = wrapper.get('[data-testid="openai-images-cooldown-card"]');
    expect(card.attributes("data-settings-section")).toBe(
      "gateway-openai-images-cooldown",
    );
    const input = card.get('[data-testid="openai-images-cooldown-minutes"]');
    expect((input.element as HTMLInputElement).value).toBe("45");

    await input.setValue("150");
    expect(
      card.find('[data-testid="openai-images-cooldown-validation-error"]').exists(),
    ).toBe(true);
    expect(
      card.get('[data-testid="openai-images-cooldown-save"]').attributes("disabled"),
    ).toBeDefined();

    await input.setValue("60");
    expect(
      card.find('[data-testid="openai-images-cooldown-validation-error"]').exists(),
    ).toBe(false);
    await card.get('[data-testid="openai-images-cooldown-save"]').trigger("click");
    await flushPromises();

    expect(updateOpenAIImagesOAuthUnavailableCooldownSettings).toHaveBeenCalledWith({
      cooldown_minutes: 60,
    });
    expect(showSuccess).toHaveBeenCalledWith(
      "admin.settings.openaiImagesCooldown.saved",
    );
  });
});
