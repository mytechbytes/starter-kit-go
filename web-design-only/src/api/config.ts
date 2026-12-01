// Where the data comes from. Set VITE_API_URL (see .env.example) to use your API; leave it empty for the demo, which
// answers in the browser from public/data.json.
export const apiUrl: string = (import.meta.env.VITE_API_URL ?? '').replace(/\/+$/, '')
export const isDemo = apiUrl === ''
