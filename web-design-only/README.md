# Dashboard template

A React admin application to start from: sign-in, registration, forgotten password, invitations, profile, settings,
users, roles, permission mapping and a dashboard. The profile has tabs and a side panel; account settings have
sections down the side and a row for each setting. It runs as a demo with no backend, and on your API by changing one setting. React, TypeScript, Vite, Tailwind
CSS, shadcn/ui on Base UI, Lucide, TanStack Query and Table, React Hook Form, Zod, Zustand, Recharts.

```bash
npm install
npm run dev      # http://localhost:5175
npm test         # simulated browser
npm run e2e      # built files in your installed Google Chrome, under a strict Content-Security-Policy
```

## Demo accounts

| Email | Role | May |
|---|---|---|
| `admin@example.com` | Administrator | Everything |
| `manager@example.com` | Manager | Add and edit users; look at roles and settings |
| `viewer@example.com` | Viewer | Look at the dashboard and users |

The password is in `public/data.json` under `credentials`. Changes you make are kept until the browser tab is closed.

The demo sends no email. After asking for a new password, or on an invited user's page, a yellow box holds the link the
email would have carried; it works in the same browser tab. A real server never gives the app such a link.

## Demo data or your API

| `VITE_API_URL` (in `.env`) | The data comes from |
|---|---|
| empty | A demo server in the browser, starting from `public/data.json`. Edit the file and open a new tab |
| `https://api.example.com/v1` | Your API |
| `/api`, with `API_PROXY=http://localhost:8080` | Your API through the development server |

Your API must follow [docs/API.md](docs/API.md). Copy `.env.example` to `.env`, then restart (the address is built in).
If an answer differs from the contract, the screen says which field. Remove `data.json` from a production build that
uses an API, as it holds the demo accounts.

**The demo protects nothing.** It runs in the browser. Real security comes from your server.

## Make it yours

| Change | File |
|---|---|
| Name, logo, menu, shortcuts | `src/app.config.ts` |
| Colours: primary blue, secondary slate, accent emerald, tertiary amber | `src/theme.css` |
| Which screen each address shows, and its permission | `src/routes.tsx` |
| The shapes of data, and the requests | `src/api/schema.ts`, `src/api/index.ts` |
| An example list, dialog, create and edit pages | `src/features/users/` |
| A record page with tabs and a side panel | `src/features/account/profile-page.tsx` |
| A settings section | `src/features/settings/settings-page.tsx` |

## Design only

These are drawn but connected to nothing, each marked **Design only** on screen: Teams, Team members, Billing, 2-step
verification, Restricted members and the "Unverified" label under the email. Their sample text is in
`src/features/settings/preview-sections.tsx` and `security-section.tsx`, not in `data.json`, and the API contract has
nothing for them. Do not release the application with them as they are.

## Rules

- Screens ask for data only through `src/api`. Build pages from `components/app` and `components/dashboard`; only
  `components/ui` imports Base UI. Tests check this.
- Check permissions with `useCan()`. It decides what is shown, not what is allowed.
- Newly generated shadcn components import the `cn` package: point them at `@/lib/utils`.
- No Tailwind Plus code is included, as its licence does not allow passing it on in a template.
