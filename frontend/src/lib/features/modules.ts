// Chaves dos módulos no Kernel (internal/platform/kernel — Manifest.Key).
export const MODULE = {
  iam: "iam",
  audit: "audit",
  egress: "egress",
  catalog: "catalog",
  contact: "contact",
  directory: "directory",
  calendar: "calendar",
  files: "files",
  search: "search",
  signum: "signum",
  tramite: "tramite",
  example: "example",
} as const;

export type ModuleKey = (typeof MODULE)[keyof typeof MODULE];
