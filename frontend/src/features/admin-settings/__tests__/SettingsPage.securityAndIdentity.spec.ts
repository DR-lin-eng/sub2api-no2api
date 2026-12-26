import { beforeEach, describe, expect, it } from "vitest";
import { flushPromises } from "@vue/test-utils";
import {
  PanelRateLimitSettingsCard,
  baseSettingsResponse,
  getPanelRateLimitSettings,
  getSettings,
  mountView,
  resetSettingsPageMocks,
  updateSettings,
} from "./helpers/settingsPageTestHarness";
import { openGeneralTab, openSecurityTab } from "./helpers/settingsPageTestFixtures";

describe("admin SettingsView security and human verification controls", () => {
  beforeEach(() => {
    resetSettingsPageMocks();
  });

  it("preserves configured reset mirrors until edited and validates before submission", async () => {
    const settings = { ...baseSettingsResponse, email_verify_enabled: true, password_reset_enabled: true,
      frontend_url_allowlist: ["https://one.example/path"] };
    getSettings.mockResolvedValueOnce(settings);
    updateSettings.mockResolvedValue(settings);
    const wrapper = mountView();
    await flushPromises();
    await openSecurityTab(wrapper);
    const input = wrapper.get('[data-testid="frontend-url-allowlist-input"]');
    expect((input.element as HTMLTextAreaElement).value).toBe("https://one.example/path");
    const save = async () => {
      await wrapper.get("form").trigger("submit.prevent");
      await flushPromises();
    };
    await save();
    expect(updateSettings.mock.calls.at(-1)?.[0]).not.toHaveProperty("frontend_url_allowlist");
    await input.setValue("https://bad.example/?redirect");
    await save();
    expect(updateSettings).toHaveBeenCalledTimes(1);
    await input.setValue(" https://two.example/ \nhttps://two.example\nhttps://three.example/app/");
    await save();
    expect(updateSettings.mock.calls.at(-1)?.[0].frontend_url_allowlist).toEqual(["https://two.example", "https://three.example/app"]);
    await input.setValue("");
    await save();
    expect(updateSettings.mock.calls.at(-1)?.[0].frontend_url_allowlist).toEqual([]);
    wrapper.unmount();
  });

  it("keeps human verification provider switches mutually exclusive", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openSecurityTab(wrapper);

    const protectionCard = wrapper
      .findAll(".card")
      .find(node => node.text().includes("admin.settings.turnstile.title"));
    expect(protectionCard).toBeDefined();

    let providerToggles = protectionCard!.findAll('input.toggle-stub');
    expect(providerToggles).toHaveLength(6);
    await providerToggles[1]!.setValue(true);

    providerToggles = protectionCard!.findAll('input.toggle-stub');
    expect((providerToggles[1]!.element as HTMLInputElement).checked).toBe(true);
    await providerToggles[2]!.setValue(true);

    providerToggles = protectionCard!.findAll('input.toggle-stub');
    expect(providerToggles.map(toggle => (toggle.element as HTMLInputElement).checked)).toEqual([
      false,
      false,
      true,
      false,
      false,
      false,
    ]);

    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();
    expect(updateSettings.mock.calls.at(-1)?.[0]).toMatchObject({
      turnstile_enabled: false,
      recaptcha_enabled: false,
      cap_enabled: true,
      tencent_captcha_enabled: false,
      aliyun_captcha_enabled: false,
      local_captcha_enabled: false,
    });
  });
  it("renders and saves Alibaba Cloud Captcha settings without widening the provider contract", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openSecurityTab(wrapper);

    const protectionCard = wrapper
      .findAll(".card")
      .find(node => node.text().includes("admin.settings.turnstile.title"));
    expect(protectionCard).toBeDefined();

    const providerToggles = protectionCard!.findAll('input.toggle-stub');
    expect(providerToggles).toHaveLength(6);
    await providerToggles[4]!.setValue(true);

    expect(wrapper.get('[data-testid="aliyun-captcha-settings"]').exists()).toBe(true);
    await wrapper.get('[data-testid="aliyun-captcha-region"]').setValue("sgp");
    await wrapper.get('[data-testid="aliyun-captcha-prefix"]').setValue("tenant-1");
    await wrapper.get('[data-testid="aliyun-captcha-scene-id"]').setValue("scene-1");
    await wrapper.get('[data-testid="aliyun-captcha-access-key-id"]').setValue("LTAI-test");
    await wrapper.get('[data-testid="aliyun-captcha-access-key-secret"]').setValue("secret-value");
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings.mock.calls.at(-1)?.[0]).toMatchObject({
      aliyun_captcha_enabled: true,
      aliyun_captcha_region: "sgp",
      aliyun_captcha_prefix: "tenant-1",
      aliyun_captcha_scene_id: "scene-1",
      aliyun_captcha_access_key_id: "LTAI-test",
      aliyun_captcha_access_key_secret: "secret-value",
      turnstile_enabled: false,
      recaptcha_enabled: false,
      cap_enabled: false,
      tencent_captcha_enabled: false,
      local_captcha_enabled: false,
    });
  });
  it("renders and saves the Tencent Captcha service site", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openSecurityTab(wrapper);

    const protectionCard = wrapper
      .findAll(".card")
      .find((node) => node.text().includes("admin.settings.turnstile.title"));
    expect(protectionCard).toBeDefined();

    const providerToggles = protectionCard!.findAll("input.toggle-stub");
    await providerToggles[3]!.setValue(true);
    expect(wrapper.get('[data-testid="tencent-captcha-settings"]').exists()).toBe(true);

    await wrapper.get('[data-testid="tencent-captcha-region"]').setValue("intl");
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings.mock.calls.at(-1)?.[0]).toMatchObject({
      tencent_captcha_enabled: true,
      tencent_captcha_region: "intl",
      turnstile_enabled: false,
      recaptcha_enabled: false,
      cap_enabled: false,
      aliyun_captcha_enabled: false,
      local_captcha_enabled: false,
    });
  });
  it("mounts panel rate limit settings only after opening the security tab", async () => {
    const wrapper = mountView();
    await flushPromises();

    expect(wrapper.find("panel-rate-limit-settings-card-stub").exists()).toBe(false);

    await openSecurityTab(wrapper);

    expect(wrapper.find("panel-rate-limit-settings-card-stub").exists()).toBe(true);
  });
  it("keeps panel rate limit settings mounted across tab switches", async () => {
    const wrapper = mountView({ PanelRateLimitSettingsCard });
    await flushPromises();

    expect(getPanelRateLimitSettings).not.toHaveBeenCalled();

    await openSecurityTab(wrapper);
    const rateInput = wrapper.get('[data-testid="panel-rate-limit-user-rpm"]');
    await rateInput.setValue("120");
    expect(getPanelRateLimitSettings).toHaveBeenCalledTimes(1);

    await openGeneralTab(wrapper);
    expect(wrapper.find('[data-testid="panel-rate-limit-user-rpm"]').exists()).toBe(true);

    await openSecurityTab(wrapper);
    expect(getPanelRateLimitSettings).toHaveBeenCalledTimes(1);
    expect(
      (wrapper.get('[data-testid="panel-rate-limit-user-rpm"]').element as HTMLInputElement)
        .value,
    ).toBe("120");
  });
  it("submits unified client IP mode without the deprecated boolean", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openSecurityTab(wrapper);

    const card = wrapper
      .findAll(".card")
      .find((node) => node.text().includes("admin.settings.apiKeyAcl.title"));
    expect(card).toBeDefined();

    await card!.get("select.select-stub").setValue("trusted_proxy");
    await card!.get("textarea").setValue("10.0.0.0/8\n203.0.113.10");
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    const payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.client_ip_resolution_mode).toBe("trusted_proxy");
    expect(payload.client_ip_trusted_proxies).toEqual([
      "10.0.0.0/8",
      "203.0.113.10",
    ]);
    expect(payload).not.toHaveProperty("api_key_acl_trust_forwarded_ip");
  });
  it("omits unchanged security switches and refreshes the baseline only on success", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openSecurityTab(wrapper);
    const save = async () => {
      await wrapper.get("form").trigger("submit.prevent");
      await flushPromises();
      return updateSettings.mock.calls.at(-1)?.[0];
    };
    const first = await save();
    for (const key of ["totp_enabled", "passkey_enabled", "session_binding_enabled", "step_up_enabled"]) {
      expect(first).not.toHaveProperty(key);
    }
    await wrapper.get('[data-testid="passkey-toggle"]').setValue(false);
    updateSettings.mockRejectedValueOnce(new Error("temporary failure"));
    expect(await save()).toHaveProperty("passkey_enabled", false);
    updateSettings.mockResolvedValueOnce({ ...baseSettingsResponse, passkey_enabled: false });
    expect(await save()).toHaveProperty("passkey_enabled", false);
    expect(await save()).not.toHaveProperty("passkey_enabled");
  });
  it("shows valid passkey RP configuration and persists the sign-in toggle", async () => {
    const wrapper = mountView();

    await flushPromises();
    await openSecurityTab(wrapper);

    const settings = wrapper.get('[data-testid="passkey-settings"]');
    const toggle = settings.get('[data-testid="passkey-toggle"]');
    expect(toggle.attributes("disabled")).toBeUndefined();
    expect(settings.text()).toContain("sub3.nebula-spaces.com");
    expect(settings.text()).toContain("https://sub3.nebula-spaces.com");
    expect(settings.text()).not.toContain("passkeyDeploymentHint");

    await toggle.setValue(false);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings).toHaveBeenCalledWith(
      expect.objectContaining({ passkey_enabled: false }),
    );
  });
  it("disables passkey sign-in when the RP configuration is unavailable", async () => {
    getSettings.mockResolvedValueOnce({
      ...baseSettingsResponse,
      passkey_enabled: false,
      passkey_configured: false,
      passkey_rp_id: "",
      passkey_rp_origins: [],
    });
    const wrapper = mountView();

    await flushPromises();
    await openSecurityTab(wrapper);

    const settings = wrapper.get('[data-testid="passkey-settings"]');
    expect(settings.get('[data-testid="passkey-toggle"]').attributes("disabled")).toBeDefined();
    const status = settings.get('[data-testid="passkey-config-status"]');
    expect(status.text()).toContain(
      "admin.settings.security.passkeyNotConfigured",
    );
    expect(status.text()).toContain("admin.settings.security.passkeyDeploymentHint");
  });
});

describe("admin SettingsView wechat connect and identity controls", () => {
  beforeEach(() => {
    resetSettingsPageMocks({ payment_visible_method_wxpay_source: "official_wxpay" });
  });

  it("loads and echoes WeChat Connect fields from the backend payload", async () => {
    const wrapper = mountView();

    await flushPromises();
    await openSecurityTab(wrapper);

    expect(
      (
        wrapper.get('[data-testid="wechat-connect-mp-app-id"]')
          .element as HTMLInputElement
      ).value,
    ).toBe("wx-app-id-123");
    expect(
      (
        wrapper.get('[data-testid="wechat-connect-open-enabled"]')
          .element as HTMLInputElement
      ).checked,
    ).toBe(false);
    expect(
      (
        wrapper.get('[data-testid="wechat-connect-mp-enabled"]')
          .element as HTMLInputElement
      ).checked,
    ).toBe(true);
    expect(wrapper.find('[data-testid="wechat-connect-scopes"]').exists()).toBe(
      false,
    );
    expect(
      wrapper
        .get('[data-testid="wechat-connect-mp-app-secret"]')
        .attributes("placeholder"),
    ).toContain("密钥已配置");
    expect(
      (
        wrapper.get('[data-testid="wechat-connect-frontend-redirect-url"]')
          .element as HTMLInputElement
      ).value,
    ).toBe("/auth/wechat/callback");
  });
  it("links GitHub OAuth Apps guide to GitHub developer settings", async () => {
    getSettings.mockResolvedValueOnce({
      ...baseSettingsResponse,
      github_oauth_enabled: true,
    });

    const wrapper = mountView();

    await flushPromises();
    await openSecurityTab(wrapper);

    const link = wrapper.get('[data-testid="github-oauth-apps-guide-link"]');
    expect(link.text()).toContain("OAuth Apps");
    expect(link.attributes("href")).toBe("https://github.com/settings/developers");
    expect(link.attributes("target")).toBe("_blank");
    expect(link.attributes("rel")).toContain("noopener");
  });
  it("saves WeChat Connect fields using the backend contract and clears the secret after save", async () => {
    const wrapper = mountView();

    await flushPromises();
    await openSecurityTab(wrapper);

    await wrapper
      .get('[data-testid="wechat-connect-mp-app-id"]')
      .setValue("wx-app-id-updated");
    await wrapper
      .get('[data-testid="wechat-connect-mp-app-secret"]')
      .setValue("new-secret");
    await wrapper
      .get('[data-testid="wechat-connect-open-enabled"]')
      .setValue(true);
    await wrapper
      .get('[data-testid="wechat-connect-mp-enabled"]')
      .setValue(true);
    await wrapper
      .get('[data-testid="wechat-connect-redirect-url"]')
      .setValue("https://admin.example.com/api/v1/auth/oauth/wechat/callback");
    await wrapper
      .get('[data-testid="wechat-connect-frontend-redirect-url"]')
      .setValue("/auth/wechat/callback");
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings).toHaveBeenCalledTimes(1);
    expect(updateSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        wechat_connect_enabled: true,
        wechat_connect_app_id: "wx-app-id-updated",
        wechat_connect_open_enabled: true,
        wechat_connect_mp_enabled: true,
        wechat_connect_mp_app_id: "wx-app-id-updated",
        wechat_connect_mp_app_secret: "new-secret",
        wechat_connect_redirect_url:
          "https://admin.example.com/api/v1/auth/oauth/wechat/callback",
        wechat_connect_frontend_redirect_url: "/auth/wechat/callback",
      }),
    );
    expect(
      (
        wrapper.get('[data-testid="wechat-connect-mp-app-secret"]')
          .element as HTMLInputElement
      ).value,
    ).toBe("");
    expect(
      wrapper
        .get('[data-testid="wechat-connect-mp-app-secret"]')
        .attributes("placeholder"),
    ).toContain("密钥已配置");
  });
  it("preserves optional OIDC compatibility flags instead of forcing them on save", async () => {
    getSettings.mockResolvedValueOnce({
      ...baseSettingsResponse,
      oidc_connect_enabled: true,
      oidc_connect_use_pkce: false,
      oidc_connect_validate_id_token: false,
    });

    const wrapper = mountView();

    await flushPromises();
    await openSecurityTab(wrapper);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings).toHaveBeenCalledTimes(1);
    expect(updateSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        oidc_connect_use_pkce: false,
        oidc_connect_validate_id_token: false,
      }),
    );
  });
});
