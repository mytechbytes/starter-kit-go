// __Name__'s screens.
import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { open } from '@/test/render'

describe('__name__', () => {
  it('shows what the server answers', async () => {
    open('/__name__')
    await screen.findByRole('heading', { name: '__Name__' })
    expect(await screen.findByText('The server has the __name__ module.')).toBeTruthy()
  })
})
