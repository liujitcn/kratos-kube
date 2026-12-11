import type { Component } from "vue";
import { defineAdminModule } from "@liujitcn/kratos-admin-core";
import "./styles/kube-table.scss";


import { LOCALE_MESSAGES } from "./locales/generated";

const viewModules = import.meta.glob<{ default: Component }>("./views/**/*.vue");

/** Manager 管理端业务模块。 */
export const managerAdminModule = defineAdminModule({
  name: "manager",
  views: viewModules,
  messages: LOCALE_MESSAGES
});
