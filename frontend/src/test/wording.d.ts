// The wording of the server the tests run with: vite.config.ts says which folder "@wording" is.
declare module '@wording/*.json' {
  const words: Record<string, string>
  export default words
}
