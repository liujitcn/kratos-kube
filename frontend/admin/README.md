<!-- prettier-ignore -->
# admin

An independent business admin workspace built on kratos-admin. It loads the official System, BI, and RAG modules alongside the local Manager module. Dependencies flow from `apps/admin` to business modules and then to `@liujitcn/kratos-admin-core`.

## Files and directories

```text
admin
├── apps/admin
│   ├── src
│   ├── package.json
│   └── README.md
├── packages/modules/manager
├── scripts
│   └── build-package.mjs
├── .gitignore
├── package.json
├── pnpm-workspace.yaml
├── README.md
├── tsconfig.json
└── turbo.json
```

| Path | Purpose |
| --- | --- |
| `apps/admin/` | Runnable thin host that starts the app and selects enabled business modules. |
| `packages/modules/manager/` | An local `@manager/admin-module` business module. |
| `scripts/build-package.mjs` | Produces packaged module source and TypeScript declarations. |
| `.gitignore` | Excludes dependencies, caches, and build artifacts. |
| `package.json` | Defines workspace commands, tooling, and runtime versions. |
| `pnpm-workspace.yaml` | Defines the host and business module workspace packages. |
| `README.md` | Documents this workspace's files and development workflow. |
| `tsconfig.json` | TypeScript configuration and source mappings for custom modules. |
| `turbo.json` | Defines development, build, package-build, and type-check tasks. |

Each directory containing a `package.json` has its own README with details about that package.

## Development

Use Node.js 24 and pnpm 10.33.4. Run `nvm install && nvm use` first. After dependency upgrades, regenerate the lockfile with `pnpm install --no-frozen-lockfile` and verify it with `pnpm install --frozen-lockfile`.

Use Core's `ProDrawer` directly for drawers and set their width with `size`. The temporary Core and System patches for `0.1.29` include the shared drawer changes, route handling and confirmation fixes. Remove both patches and their `patchedDependencies` entries together after upgrading to packages that include these changes. Regenerate the lockfile and run `pnpm test` to verify the installed packages.

`patches/braces@3.0.3.patch` bounds parser and AST traversal depth for CVE-2026-93687, which has no upstream fixed release. The audit exception applies only to this patch. Run `pnpm test:dependency-security` before `pnpm audit --audit-level high`; remove the patch, this exception and its regression tests together when an upstream fix becomes available.

```bash
pnpm install
pnpm dev
pnpm type:check
pnpm build
pnpm build:package
pnpm package
```

| Command | Purpose |
| --- | --- |
| `pnpm dev` | Starts the `apps/admin` development server. |
| `pnpm type:check` | Checks types in the host and all business modules. |
| `pnpm build` | Builds the host application. |
| `pnpm build:package` | Creates local package directories for custom modules. |
| `pnpm package` | Builds custom modules and creates npm packages. |

Keep business APIs, RPCs, pages, and components in `packages/modules/<module>/src`. Backend menu component paths for business pages must use the module prefix, such as `shop/index/index`.

The host module manifest is `apps/admin/src/module-manifest.ts`. It loads System, BI, RAG, and Manager in that order. The host uses the BI and RAG packages for the `bi/*` and `rag/*` menu components. `apps/admin/src/modules.ts` loads and exports the enabled modules. When adding another module, update the host dependencies and manifest.

Module registration order only controls explicit `staticViews` replacements: a later module replaces the same static view key. Ordinary business pages are isolated by `<module>/<view>` and cannot replace another module's page by reusing its name.

Use Vue Router for navigation between modules. Cross-module code may only use public npm subpaths; the host must not import module `src` directories.
