import { bootstrapAdminApp, registerLocaleChangeHandler, setAdminDocumentTitle } from "@liujitcn/kratos-admin-core";
import adminModules from "./modules";

const globalState = JSON.parse(window.localStorage.getItem("admin-global") ?? "null") as {
  primary?: string;
  isDark?: boolean;
} | null;
if (globalState) {
  const dot = document.querySelectorAll<HTMLElement>(".dot i");
  const html = document.querySelector("html");
  if (globalState.primary) dot.forEach(item => (item.style.background = globalState.primary ?? ""));
  if (globalState.isDark && html) html.style.background = "#141414";
}

void bootstrapAdminApp({ modules: adminModules }).then(app => {
  const router = app.config.globalProperties.$router;
  // 菜单刷新只更新路由记录，当前路由的 meta 仍是切换前的快照。
  registerLocaleChangeHandler(() => {
    const { meta } = router.resolve(router.currentRoute.value.fullPath);
    if (!meta.titleKey && typeof meta.title === "string") setAdminDocumentTitle(meta.title);
  });
});
