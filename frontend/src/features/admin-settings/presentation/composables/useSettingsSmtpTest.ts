import { ref } from "vue";
import { useI18n } from "vue-i18n";
import { useAppStore } from "@/core/stores/appStore";
import { extractApiErrorMessage } from "@/core/utils/apiError";
import {
  sendTestEmail as sendTestEmailAction,
  testSmtpConnection as testSmtpConnectionAction,
} from "@/features/admin-settings/data/datasources/adminSettingsActions";
import type { SettingsForm } from "./settingsForm";

export function useSettingsSmtpTest(form: SettingsForm) {
  const { t } = useI18n();
  const appStore = useAppStore();

  const testingSmtp = ref(false);
  const sendingTestEmail = ref(false);
  const smtpPasswordManuallyEdited = ref(false);
  const testEmailAddress = ref("");

  async function testSmtpConnection() {
    testingSmtp.value = true;
    try {
      const smtpPasswordForTest = smtpPasswordManuallyEdited.value
        ? form.smtp_password
        : "";
      const result = await testSmtpConnectionAction({
        smtp_host: form.smtp_host,
        smtp_port: form.smtp_port,
        smtp_username: form.smtp_username,
        smtp_password: smtpPasswordForTest,
        smtp_use_tls: form.smtp_use_tls,
      });
      appStore.showSuccess(
        result.message || t("admin.settings.smtpConnectionSuccess"),
      );
    } catch (error: unknown) {
      appStore.showError(
        extractApiErrorMessage(error, t("admin.settings.failedToTestSmtp")),
      );
    } finally {
      testingSmtp.value = false;
    }
  }

  async function sendTestEmail() {
    if (!testEmailAddress.value) {
      appStore.showError(t("admin.settings.testEmail.enterRecipientHint"));
      return;
    }

    sendingTestEmail.value = true;
    try {
      const smtpPasswordForSend = smtpPasswordManuallyEdited.value
        ? form.smtp_password
        : "";
      const result = await sendTestEmailAction({
        email: testEmailAddress.value,
        smtp_host: form.smtp_host,
        smtp_port: form.smtp_port,
        smtp_username: form.smtp_username,
        smtp_password: smtpPasswordForSend,
        smtp_from_email: form.smtp_from_email,
        smtp_from_name: form.smtp_from_name,
        smtp_use_tls: form.smtp_use_tls,
      });
      appStore.showSuccess(result.message || t("admin.settings.testEmailSent"));
    } catch (error: unknown) {
      appStore.showError(
        extractApiErrorMessage(error, t("admin.settings.failedToSendTestEmail")),
      );
    } finally {
      sendingTestEmail.value = false;
    }
  }

  return {
    sendTestEmail,
    sendingTestEmail,
    smtpPasswordManuallyEdited,
    testEmailAddress,
    testSmtpConnection,
    testingSmtp,
  };
}
