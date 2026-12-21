# Vendored `paseo-plugin-genui/shared/core`

Source: `paseo-plugin-genui@0.3.3` (`shared/core/*.ts`), Apache-2.0 License (see `LICENSE`).

Pure TypeScript compiler, evaluator, and Markdown fallback (`specToMarkdown` / `toMarkdown`) with zero runtime dependencies.

Implementation files include a top-level `// @ts-nocheck` header because AgentsView enables `noUncheckedIndexedAccess: true` in `tsconfig.json`, while upstream targets standard `strict: true`. Public contract files (`index.ts`, `ast.ts`, `types.ts`) remain strictly type-checked.
