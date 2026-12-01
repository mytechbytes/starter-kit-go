// The module's part of the tests' stand-in server.
import { type Route, ok } from '@/test/fake-api/kit'

export function reset() {}

export const routes: Route[] = [['GET', '/__name__', () => ok({ module: '__name__' })]]
