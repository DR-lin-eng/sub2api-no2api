import { tablePageSizeMax, tablePageSizeMin } from "./settingsForm";
import type { SettingsSaveValidationError } from "./settingsSavePreparation";

interface SettingsValidationToastDeps {
  t: (key: string, params?: Record<string, unknown>) => string;
  localText: (zh: string, en: string) => string;
  showError: (message: string) => void;
}

export function showSettingsSaveValidationError(
  error: SettingsSaveValidationError,
  { t, localText, showError }: SettingsValidationToastDeps,
): void {
  switch (error.kind) {
    case "frontendURLAllowlist":
      showError(t("admin.settings.registration.frontendUrlAllowlistInvalid", { line: error.line }));
      return;
    case "tableDefaultPageSize":
      showError(
        t("admin.settings.site.tableDefaultPageSizeRangeError", {
          min: tablePageSizeMin,
          max: tablePageSizeMax,
        }),
      );
      return;
    case "tablePageSizeOptions":
      showError(
        t("admin.settings.site.tablePageSizeOptionsFormatError", {
          min: tablePageSizeMin,
          max: tablePageSizeMax,
        }),
      );
      return;
    case "loginAgreementDocumentRequired":
      showError(
        localText(
          "启用登录条款确认时，至少需要保留一份文档。",
          "At least one document is required when login agreement is enabled.",
        ),
      );
      return;
    case "loginAgreementDocumentTitleRequired":
      showError(
        localText(
          "登录条款文档名称不能为空。",
          "Login agreement document title cannot be empty.",
        ),
      );
      return;
    case "duplicateLoginAgreementDocumentId":
      showError(
        localText(
          `登录条款文档路由不能重复：/legal/${error.documentId}`,
          `Login agreement document routes cannot be duplicated: /legal/${error.documentId}`,
        ),
      );
      return;
    case "duplicateDefaultSubscription":
      showError(
        t("admin.settings.defaults.defaultSubscriptionsDuplicate", {
          groupId: error.groupId,
        }),
      );
      return;
    case "duplicateAuthSourceDefaultSubscription":
      showError(
        `${error.sourceTitle}: ${t(
          "admin.settings.defaults.defaultSubscriptionsDuplicate",
          { groupId: error.groupId },
        )}`,
      );
      return;
    case "conflictingWeChatApplications":
      showError(
        localText(
          "公众号和移动应用不能同时启用。",
          "Official Account and Mobile App cannot be enabled at the same time.",
        ),
      );
  }
}
