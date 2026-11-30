import { beforeEach, describe, expect, it } from "vitest";
import { defineComponent, h } from "vue";
import { flushPromises } from "@vue/test-utils";
import {
  adminSettingsFetch,
  baseSettingsResponse,
  fetchPublicSettings,
  getProviders,
  getSettings,
  mountView,
  resetSettingsPageMocks,
  showSuccess,
  updateProvider,
  updateSettings,
  updateWebSearchEmulationConfig,
} from "./helpers/settingsPageTestHarness";
import {
  openFeaturesTab,
  openGatewayTab,
  openGeneralTab,
  openPaymentTab,
  openPerformanceTab,
} from "./helpers/settingsPageTestFixtures";

describe("admin SettingsView core, features, performance, and payment controls", () => {
  beforeEach(() => {
    resetSettingsPageMocks();
  });

  it("submits stream mode performance optimization from the performance tab", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openPerformanceTab(wrapper);

    const toggle = wrapper.get('[data-testid="stream-mode-performance-toggle"]');
    await toggle.setValue(true);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    const payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.stream_mode_performance_enabled).toBe(true);
  });
  it("shows and saves automatic public models under the enabled model plaza", async () => {
    getSettings.mockResolvedValueOnce({
      ...baseSettingsResponse,
      model_plaza_enabled: true,
      model_plaza_require_auth: false,
      model_plaza_auto_public_models: false,
      model_plaza_description: "",
    });
    const wrapper = mountView();
    await flushPromises();
    await openFeaturesTab(wrapper);

    const card = wrapper
      .findAll(".card")
      .find((node) => node.text().includes("admin.settings.features.modelPlaza.title"));
    expect(card).toBeDefined();

    const toggles = card!.findAll('input[type="checkbox"]');
    expect(toggles).toHaveLength(3);
    expect((toggles[2]!.element as HTMLInputElement).checked).toBe(false);
    await toggles[2]!.setValue(true);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    const payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.model_plaza_auto_public_models).toBe(true);
  });
  it("shows and saves the IPv6 egress management UI switch", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openFeaturesTab(wrapper);

    const card = wrapper
      .findAll(".card")
      .find((node) => node.text().includes("admin.settings.features.ipv6Egress.title"));
    expect(card).toBeDefined();

    const toggle = card!.get('input[type="checkbox"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(false);
    await toggle.setValue(true);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    const payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.ipv6_egress_ui_enabled).toBe(true);
  });
  it("loads and saves support chat message retention days", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openFeaturesTab(wrapper);

    const input = wrapper.get("#support-chat-retention-days");
    expect((input.element as HTMLInputElement).value).toBe("30");
    expect((input.element as HTMLInputElement).disabled).toBe(false);
    await input.setValue("90");
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    const payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.support_chat_retention_enabled).toBe(true);
    expect(payload.support_chat_retention_days).toBe(90);
  });
  it("loads and saves the compact home setting from the general tab", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openGeneralTab(wrapper);

    const toggle = wrapper.get('[data-testid="compact-home-toggle"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(false);
    await toggle.setValue(true);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    const payload = updateSettings.mock.calls.at(-1)?.[0] as Record<string, unknown>;
    expect(payload.compact_home_enabled).toBe(true);
  });
  it("keeps the main save, web search, refresh, and notification order", async () => {
    const wrapper = mountView();
    await flushPromises();
    await openGatewayTab(wrapper);

    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings).toHaveBeenCalledTimes(1);
    expect(updateWebSearchEmulationConfig).toHaveBeenCalledTimes(1);
    expect(fetchPublicSettings).toHaveBeenCalledTimes(1);
    expect(adminSettingsFetch).toHaveBeenCalledTimes(1);
    expect(showSuccess).toHaveBeenCalledWith("admin.settings.settingsSaved");
    expect(updateSettings.mock.invocationCallOrder[0]).toBeLessThan(
      updateWebSearchEmulationConfig.mock.invocationCallOrder[0]!,
    );
    expect(
      updateWebSearchEmulationConfig.mock.invocationCallOrder[0],
    ).toBeLessThan(fetchPublicSettings.mock.invocationCallOrder[0]!);
    expect(fetchPublicSettings.mock.invocationCallOrder[0]).toBeLessThan(
      adminSettingsFetch.mock.invocationCallOrder[0]!,
    );
    expect(adminSettingsFetch.mock.invocationCallOrder[0]).toBeLessThan(
      showSuccess.mock.invocationCallOrder.at(-1)!,
    );
  });
  it("does not render legacy visible payment method controls", async () => {
    const wrapper = mountView();

    await flushPromises();
    await openPaymentTab(wrapper);

    expect(wrapper.text()).not.toContain("可见方式");
    expect(wrapper.text()).not.toContain("支付来源");
  });
  it("links payment guidance to README sections instead of removed payment docs", async () => {
    const wrapper = mountView();

    await flushPromises();
    await openPaymentTab(wrapper);

    const paymentLinks = wrapper
      .findAll("a")
      .filter((node) =>
        ["查看支付配置说明", "查看支持的支付方式"].includes(node.text()),
      );

    expect(paymentLinks).toHaveLength(2);
    expect(paymentLinks[0]?.attributes("href")).toBe(
      "https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/PAYMENT_CN.md",
    );
    expect(paymentLinks[1]?.attributes("href")).toBe(
      "https://github.com/DR-lin-eng/sub2api-no2api/blob/main/docs/PAYMENT_CN.md#支持的支付方式",
    );
    for (const link of paymentLinks) {
      expect(link.attributes("href")).toContain("docs/PAYMENT");
    }
  });
  it("does not submit legacy visible payment method settings", async () => {
    const wrapper = mountView();

    await flushPromises();
    await openPaymentTab(wrapper);
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings).toHaveBeenCalledTimes(1);
    const payload = updateSettings.mock.calls[0]?.[0];
    expect(payload).not.toHaveProperty("payment_visible_method_alipay_source");
    expect(payload).not.toHaveProperty("payment_visible_method_wxpay_source");
    expect(payload).not.toHaveProperty("payment_visible_method_alipay_enabled");
    expect(payload).not.toHaveProperty("payment_visible_method_wxpay_enabled");
  });
  it("submits affiliate_enabled toggle without overwriting affiliate rebate policy fields", async () => {
    getSettings.mockResolvedValueOnce({
      ...baseSettingsResponse,
      affiliate_enabled: true,
      affiliate_admin_recharge_enabled: true,
    });

    const wrapper = mountView();

    await flushPromises();
    await wrapper.find("form").trigger("submit.prevent");
    await flushPromises();

    expect(updateSettings).toHaveBeenCalledTimes(1);
    const payload = updateSettings.mock.calls[0]?.[0];
    expect(payload).toEqual(
      expect.objectContaining({
        affiliate_enabled: true,
      }),
    );
    expect(payload).not.toHaveProperty("affiliate_admin_recharge_enabled");
    expect(payload).not.toHaveProperty("affiliate_rebate_rate");
    expect(payload).not.toHaveProperty("affiliate_rebate_freeze_hours");
    expect(payload).not.toHaveProperty("affiliate_rebate_duration_days");
    expect(payload).not.toHaveProperty("affiliate_rebate_per_invitee_cap");
  });
  it("updates provider enablement immediately and reloads providers", async () => {
    const provider = {
      id: 7,
      provider_key: "alipay",
      name: "Official Alipay",
      config: {},
      supported_types: ["alipay"],
      enabled: false,
      payment_mode: "",
      refund_enabled: false,
      allow_user_refund: false,
      limits: "",
      sort_order: 0,
    };
    getProviders.mockReset();
    getProviders
      .mockResolvedValueOnce({ data: [provider] })
      .mockResolvedValueOnce({ data: [{ ...provider, enabled: true }] });
    updateProvider.mockResolvedValue({ data: { ...provider, enabled: true } });

    const PaymentProviderListStub = defineComponent({
      emits: ["toggleField"],
      setup(_, { emit }) {
        return () =>
          h(
            "button",
            {
              class: "provider-toggle-stub",
              onClick: () => emit("toggleField", provider, "enabled"),
            },
            "toggle provider",
          );
      },
    });

    const wrapper = mountView({
      PaymentProviderList: PaymentProviderListStub,
    });

    await flushPromises();
    await openPaymentTab(wrapper);
    await wrapper.get(".provider-toggle-stub").trigger("click");
    await flushPromises();

    expect(updateProvider).toHaveBeenCalledWith(7, { enabled: true });
    expect(getProviders).toHaveBeenCalledTimes(2);
  });
  it("passes translated upload and remove labels to the payment help image uploader", async () => {
    const wrapper = mountView();

    await flushPromises();
    await openPaymentTab(wrapper);

    const imageUploads = wrapper.findAll(".image-upload-stub");
    expect(imageUploads.length).toBeGreaterThan(0);

    const paymentHelpImageUpload = imageUploads.find(
      (node) => node.attributes("data-placeholder") === "admin.settings.payment.helpImagePlaceholder",
    );

    expect(paymentHelpImageUpload).toBeDefined();
    expect(paymentHelpImageUpload?.attributes("data-upload-label")).toBe("上传图片");
    expect(paymentHelpImageUpload?.attributes("data-remove-label")).toBe("移除");
  });
  it("normalizes null supported_types from API so provider card stays visible", async () => {
    // Backend returns null for supported_types when the list is empty
    // (Go nil slice → JSON null). Without normalization, ProviderCard's
    // isSelected() throws TypeError on null.includes(), causing the card
    // to vanish from the list.
    const providerWithNullTypes = {
      id: 42,
      provider_key: "easypay",
      name: "EasyPay",
      config: {},
      supported_types: null as unknown as string[],
      enabled: true,
      payment_mode: "",
      refund_enabled: false,
      allow_user_refund: false,
      limits: "",
      sort_order: 0,
    };
    getProviders.mockReset();
    getProviders.mockResolvedValue({ data: [providerWithNullTypes] });

    let receivedProviders: Array<Record<string, unknown>> = [];
    const PaymentProviderListCapture = defineComponent({
      props: {
        providers: {
          type: Array,
          default: () => [],
        },
      },
      setup(props) {
        return () => {
          receivedProviders = props.providers as Array<Record<string, unknown>>;
          return h("div", { class: "provider-list-capture" });
        };
      },
    });

    const wrapper = mountView({
      PaymentProviderList: PaymentProviderListCapture,
    });

    await flushPromises();
    await openPaymentTab(wrapper);

    // The provider should still be in the list
    expect(receivedProviders.length).toBe(1);
    // supported_types should be normalized to an empty array, not null
    expect(Array.isArray(receivedProviders[0].supported_types)).toBe(true);
    expect(receivedProviders[0].supported_types).toEqual([]);
  });
});
