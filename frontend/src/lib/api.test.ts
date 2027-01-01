import { expect, test, vi } from 'vitest'
import { backend } from '../test/setup'
import { api, b64ToBytes, errText } from './api'

test('calls the Go method of the same name', async () => {
  backend.OpenTerm = vi.fn(async () => 'id1')
  expect(await api.OpenTerm('h', 80)).toBe('id1')
  expect(backend.OpenTerm).toHaveBeenCalledWith('h', 80)
})

test('a missing Go method is an error with its name', async () => {
  await expect(api.Nope()).rejects.toThrow('Nope')
})

test('errText handles everything Go and JS throw', () => {
  expect(errText('plain')).toBe('plain')
  expect(errText(new Error('boom'))).toBe('boom')
  expect(errText({ message: 'obj' })).toBe('obj')
  expect(errText(undefined)).toBe('undefined')
})

test('terminal bytes survive base64, including invalid UTF-8', () => {
  const bytes = [0, 27, 91, 255, 128, 195, 40]
  expect([...b64ToBytes(btoa(String.fromCharCode(...bytes)))]).toEqual(bytes)
  expect(b64ToBytes('')).toHaveLength(0)
})
