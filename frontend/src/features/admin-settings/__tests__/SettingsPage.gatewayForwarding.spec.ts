import { beforeEach, describe, expect, it } from "vitest";
import { flushPromises } from "@vue/test-utils";
import {
  baseSettingsResponse,
  getSettings,
  mountView,
  resetSettingsPageMocks,
  updateSettings,
} from "./helpers/settingsPageTestHarness";
import { openGatewayTab } from "./helpers/settingsPageTestFixtures";

describe("admin SettingsView gateway forwarding controls", () => {
  beforeEach(() => {
    resetSettingsPageMocks();
  });

  it("controls the OpenAI WS account mode router from gateway settings", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const toggle = wrapper.get('[data-testid="openai-ws-mode-router-v2-toggle"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(false);
    await toggle.setValue(true);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    const payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.openai_ws_mode_router_v2_enabled).toBe(true);
  });
  it("saves the global OpenAI OAuth relay from gateway settings", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const toggle = wrapper.get('[data-testid="openai-oauth-force-relay-toggle"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(false);
    await toggle.setValue(true);
    await wrapper.get('[data-testid="openai-oauth-force-relay-url"]').setValue(
      "https://relay.example/backend-api/codex",
    );
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    const payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.openai_oauth_force_relay_enabled).toBe(true);
    expect(payload.openai_oauth_force_relay_base_url).toBe(
      "https://relay.example/backend-api/codex",
    );
  });
  it("saves the OpenAI OAuth attestation switch from gateway settings", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const toggle = wrapper.get('[data-testid="openai-oauth-attestation-toggle"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(false);
    await toggle.setValue(true);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    const payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.openai_oauth_attestation_enabled).toBe(true);
  });
  it("saves the account-scoped Lenovo attribution switch from gateway settings", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const toggle = wrapper.get('[data-testid="openai-lenovo-attribution-toggle"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(false);
    await toggle.setValue(true);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    const payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.openai_lenovo_attribution_enabled).toBe(true);
  });
  it("reloads persisted attestation and Lenovo switches and retains them on unrelated saves", async () => {
    const stored = { ...baseSettingsResponse, openai_oauth_attestation_enabled: true, openai_lenovo_attribution_enabled: true };
    getSettings.mockResolvedValue(stored);
    updateSettings.mockImplementation(async (payload) => ({ ...stored, ...payload }));
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);
    for (const name of ["openai-oauth-attestation-toggle", "openai-lenovo-attribution-toggle"]) {
      expect((wrapper.get(`[data-testid="${name}"]`).element as HTMLInputElement).checked).toBe(true);
    }
    await wrapper.get('[data-testid="openai-visible-output-ttft-toggle"]').setValue(false);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();
    expect(updateSettings.mock.calls.at(-1)?.[0]).toMatchObject({ openai_oauth_attestation_enabled: true, openai_lenovo_attribution_enabled: true });
    expect((wrapper.get('[data-testid="openai-lenovo-attribution-toggle"]').element as HTMLInputElement).checked).toBe(true);
    wrapper.unmount();
  });
  it("reloads the persisted relay and retains it when saving other settings", async () => {
    const relayURL = "https://relay.example/backend-api/codex";
    getSettings.mockResolvedValue({
      ...baseSettingsResponse,
      openai_oauth_force_relay_enabled: true,
      openai_oauth_force_relay_base_url: relayURL,
    });

    const firstView = mountView();
    await flushPromises();
    firstView.unmount();

    const reloadedView = mountView();
    await flushPromises();
    await openGatewayTab(reloadedView);

    const toggle = reloadedView.get('[data-testid="openai-oauth-force-relay-toggle"]');
    const input = reloadedView.get('[data-testid="openai-oauth-force-relay-url"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(true);
    expect((input.element as HTMLInputElement).value).toBe(relayURL);

    await reloadedView.get('[data-testid="openai-visible-output-ttft-toggle"]').setValue(false);
    await reloadedView.find("form").trigger("submit.prevent");
    await flushPromises();

    const payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.openai_oauth_force_relay_enabled).toBe(true);
    expect(payload.openai_oauth_force_relay_base_url).toBe(relayURL);
    reloadedView.unmount();
  });
  it("loads, saves and restores independent image scheduling in gateway settings", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);
    const toggle = wrapper.get('[data-testid="image-independent-scheduling-toggle"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(false);
    await toggle.setValue(true);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();
    expect(updateSettings.mock.calls.at(-1)?.[0]).toHaveProperty("image_independent_scheduling_enabled", true);
    wrapper.unmount();

    getSettings.mockResolvedValueOnce({ ...baseSettingsResponse, image_independent_scheduling_enabled: true });
    const restored = mountView();
    await flushPromises();
    await openGatewayTab(restored);
    const restoredToggle = restored.get('[data-testid="image-independent-scheduling-toggle"]');
    expect((restoredToggle.element as HTMLInputElement).checked).toBe(true);
    await restoredToggle.setValue(false);
    await restored.find("form").trigger("submit.prevent");
    await flushPromises();
    expect(updateSettings.mock.calls.at(-1)?.[0]).toHaveProperty("image_independent_scheduling_enabled", false);
    restored.unmount();
  });
  it("defaults to App images and persists the legacy rollback toggle", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);
    const toggle = wrapper.get('[data-testid="openai-images-legacy-toggle"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(false);
    await toggle.setValue(true);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();
    expect(updateSettings.mock.calls.at(-1)?.[0]).toHaveProperty("openai_images_legacy_enabled", true);
    wrapper.unmount();
    getSettings.mockResolvedValueOnce({ ...baseSettingsResponse, openai_images_legacy_enabled: true });
    const restored = mountView();
    await flushPromises();
    await openGatewayTab(restored);
    const restoredToggle = restored.get('[data-testid="openai-images-legacy-toggle"]');
    expect((restoredToggle.element as HTMLInputElement).checked).toBe(true);
    await restoredToggle.setValue(false);
    await restored.find("form").trigger("submit.prevent");
    await flushPromises();
    expect(updateSettings.mock.calls.at(-1)?.[0]).toHaveProperty("openai_images_legacy_enabled", false);
    restored.unmount();
  });
  it("saves and restores account location controls", async () => {
    getSettings.mockResolvedValueOnce({ ...baseSettingsResponse, openai_location_enabled: true, openai_location_latitude: 31.2304, openai_location_longitude: 121.4737 });
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);
    const latitude = wrapper.get('[data-testid="openai-location-latitude"]');
    const longitude = wrapper.get('[data-testid="openai-location-longitude"]');
    const toggle = wrapper.get('[data-testid="openai-location-toggle"]');
    expect((latitude.element as HTMLInputElement).value).toBe("31.2304");
    await longitude.setValue("120.1234");
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();
    expect(updateSettings.mock.calls.at(-1)?.[0]).toMatchObject({ openai_location_enabled: true, openai_location_latitude: 31.2304, openai_location_longitude: 120.1234 });
    await toggle.setValue(false);
    expect((latitude.element as HTMLInputElement).disabled).toBe(true);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();
    const payload = updateSettings.mock.calls.at(-1)?.[0];
    expect(payload).toMatchObject({ openai_location_enabled: false, openai_location_latitude: 31.2304 });
    wrapper.unmount();
    getSettings.mockResolvedValueOnce({ ...baseSettingsResponse, ...payload });
    const restored = mountView();
    await flushPromises();
    await openGatewayTab(restored);
    expect((restored.get('[data-testid="openai-location-toggle"]').element as HTMLInputElement).checked).toBe(false);
    expect((restored.get('[data-testid="openai-location-longitude"]').element as HTMLInputElement).value).toBe("120.1234");
    restored.unmount();
  });
  it("loads, saves and restores request timezone controls from gateway settings", async () => {
    getSettings.mockResolvedValueOnce({
      ...baseSettingsResponse,
      openai_request_timezone_enabled: true,
      openai_request_timezone: "America/New_York",
    });
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);
    const input = wrapper.get('[data-testid="openai-request-timezone-input"]');
    const toggle = wrapper.get('[data-testid="openai-request-timezone-toggle"]');
    expect((input.element as HTMLInputElement).value).toBe("America/New_York");
    expect((toggle.element as HTMLInputElement).checked).toBe(true);
    await input.setValue("  Asia/Tokyo  ");
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();
    let payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.openai_request_timezone_enabled).toBe(true);
    expect(payload.openai_request_timezone).toBe("Asia/Tokyo");
    await toggle.setValue(false);
    expect((input.element as HTMLInputElement).disabled).toBe(true);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();
    payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.openai_request_timezone_enabled).toBe(false);
    expect(payload.openai_request_timezone).toBe("Asia/Tokyo");
    wrapper.unmount();
    getSettings.mockResolvedValueOnce({ ...baseSettingsResponse, ...payload });
    const reloaded = mountView();
    await flushPromises();
    await openGatewayTab(reloaded);
    expect((reloaded.get('[data-testid="openai-request-timezone-toggle"]').element as HTMLInputElement).checked).toBe(false);
    expect((reloaded.get('[data-testid="openai-request-timezone-input"]').element as HTMLInputElement).value).toBe("Asia/Tokyo");
    reloaded.unmount();
  });
  it("switches OpenAI TTFT to the legacy measurement from gateway settings", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const toggle = wrapper.get('[data-testid="openai-visible-output-ttft-toggle"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(true);
    await toggle.setValue(false);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    const payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.openai_visible_output_ttft_enabled).toBe(false);
  });
  it("loads usage detail access as disabled and saves an explicit enable", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    const toggle = wrapper.get('[data-testid="allow-user-view-usage-details"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(false);

    await toggle.setValue(true);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings.mock.calls.at(-1)?.[0]).toMatchObject({
      allow_user_view_usage_details: true,
    });
  });
  it("submits Anthropic cache TTL injection gateway setting", async () => {
    getSettings.mockResolvedValueOnce({
      ...baseSettingsResponse,
      enable_anthropic_cache_ttl_1h_injection: true,
    });

    const wrapper = mountView();

    await flushPromises();
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings).toHaveBeenCalledTimes(1);
    expect(updateSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        enable_anthropic_cache_ttl_1h_injection: true,
      }),
    );
  });
  it("submits message cache_control rewrite gateway setting", async () => {
    getSettings.mockResolvedValueOnce({
      ...baseSettingsResponse,
      rewrite_message_cache_control: true,
    });

    const wrapper = mountView();

    await flushPromises();
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings).toHaveBeenCalledTimes(1);
    expect(updateSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        rewrite_message_cache_control: true,
      }),
    );
  });
  it("submits Claude OAuth system prompt injection gateway settings", async () => {
    const blocks = `[{"type":"text","text":"custom block","cache_control":true}]`;
    getSettings.mockResolvedValueOnce({
      ...baseSettingsResponse,
      enable_claude_oauth_system_prompt_injection: false,
      claude_oauth_system_prompt_blocks: blocks,
    });

    const wrapper = mountView();

    await flushPromises();
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings).toHaveBeenCalledTimes(1);
    expect(updateSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        enable_claude_oauth_system_prompt_injection: false,
      }),
    );
    const payload = updateSettings.mock.calls[0][0] as {
      claude_oauth_system_prompt_blocks: string;
    };
    expect(JSON.parse(payload.claude_oauth_system_prompt_blocks)).toEqual([
      {
        enabled: true,
        type: "text",
        text: "custom block",
        cache_control: {
          type: "ephemeral",
          ttl: "5m",
        },
      },
    ]);
  });
  it("submits Antigravity user agent version gateway setting", async () => {
    getSettings.mockResolvedValueOnce({
      ...baseSettingsResponse,
      antigravity_user_agent_version: "1.23.2",
    });

    const wrapper = mountView();

    await flushPromises();
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings).toHaveBeenCalledTimes(1);
    expect(updateSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        antigravity_user_agent_version: "1.23.2",
      }),
    );
  });
  it("loads and saves Codex version settings without submitting the synchronized value", async () => {
    getSettings.mockResolvedValueOnce({
      ...baseSettingsResponse,
      openai_codex_client_version: " 0.150.0 ",
      openai_codex_client_version_synced: "0.151.0",
      openai_codex_version_auto_sync_enabled: false,
    });

    const wrapper = mountView();

    await flushPromises();
    await openGatewayTab(wrapper);

    expect(
      (wrapper.get('[data-testid="openai-codex-client-version"]').element as HTMLInputElement)
        .value,
    ).toBe(" 0.150.0 ");
    expect(wrapper.get('[data-testid="openai-codex-synced-version"]').text()).toBe(
      "0.151.0",
    );

    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    const payload = updateSettings.mock.calls[0]?.[0];
    expect(payload).toEqual(
      expect.objectContaining({
        openai_codex_client_version: "0.150.0",
        openai_codex_version_auto_sync_enabled: false,
      }),
    );
    expect(payload).not.toHaveProperty("openai_codex_client_version_synced");
  });
});
