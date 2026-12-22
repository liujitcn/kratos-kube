import type { Component } from "vue";
import { defineAdminModule } from "@liujitcn/kratos-admin-core";
import { ADMIN_AI_EXTENSION, type AdminAiFlowBlockRenderer } from "@liujitcn/kratos-admin-system";
import KubeInputForm from "./components/ai/KubeInputForm.vue";
import "./styles/kube-table.scss";

import { LOCALE_MESSAGES } from "./locales/generated";

const viewModules = import.meta.glob<{ default: Component }>("./views/**/*.vue");

const aiFlowBlockRenderers: AdminAiFlowBlockRenderer[] = [
  {
    key: "kube-input-form",
    component: KubeInputForm,
    types: ["input_form"]
  }
];

/** Manager 管理端业务模块。 */
export const managerAdminModule = defineAdminModule({
  name: "manager",
  views: viewModules,
  messages: LOCALE_MESSAGES,
  extensions: {
    [ADMIN_AI_EXTENSION]: {
      flowBlockRenderers: aiFlowBlockRenderers
    }
  }
});
