---
name: web
description: Use for Narita storefront and staff console UI work in Go HTML templates, CSS and browser JavaScript, including responsive layouts, forms, accessibility, browser compatibility and Core Web Vitals. Not for backend-only or native mobile changes.
---

Follow Narita workflows over generic examples. For copy-only edits, follow nearby templates. For web platform work, look up the relevant Chrome guide before choosing an implementation.

## Choose a guide

Search the [local guides](../../modern-web-guidance/guides/) by filename or heading. Start with the closest match and read only relevant sections, including browser support and fallbacks.

| Task | Starting guide |
| --- | --- |
| Template semantics and native controls | [HTML](../../modern-web-guidance/guides/html/html.md) |
| Phone and desktop layouts | [Responsive design](../../modern-web-guidance/guides/css/responsive-design.md) |
| Checkout forms and autofill | [Forms](../../modern-web-guidance/guides/forms/forms.md) or [address autofill](../../modern-web-guidance/guides/forms/autofill-address-form.md) |
| Keyboard, focus and screen readers | [Accessibility](../../modern-web-guidance/guides/accessibility/accessibility.md) |
| Browser events and interaction logic | [JavaScript](../../modern-web-guidance/guides/js/js.md) |
| Loading and interaction latency | [Performance](../../modern-web-guidance/guides/performance/performance.md) |

For unclear matches, use the [Modern Web Guidance search workflow](../../modern-web-guidance/SKILL.md#primary-workflow) with a short generic query, not project data. Use the version below instead of `@latest` to match the local snapshot. Run from the repository root:

```sh
npx -y modern-web-guidance@1.0.4 search "autofill address form" --telemetry=false
npx -y modern-web-guidance@1.0.4 retrieve autofill-address-form --telemetry=false
```

Adapt examples to the existing Go templates and browser assets. Rebuild the preview and [check desktop and phone layouts](../../../CONTRIBUTING.md#check-desktop-and-phone-layouts). Run `sh ops/check` for the changed files.
