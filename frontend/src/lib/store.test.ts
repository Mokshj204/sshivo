import { beforeEach, expect, test, vi } from 'vitest'
import { backend } from '../test/setup'
import {
  app,
  closePane,
  closeTab,
  requestClosePane,
  requestCloseTabs,
  sftpIds,
  startDrop,
  handleDrop,
  leaves,
  libraryLocked,
  moveTab,
  openPaneFiles,
  confirmReplace,
  openHost,
  openQuick,
  requestVault,
  saveSettings,
  sendToTerminal,
  splitPane,
  termIds,
  vaultDialogClosed,
} from './store.svelte'
import type { Host, Settings, TermTab, Transfer } from './types'

beforeEach(() => {
  app.tabs = []
  app.active = 'home'
  app.toasts = []
  app.drop = null
  app.dialog = null
  app.transfers = []
  app.vaultModal = false
  app.vault = { exists: false, unlocked: false, hasRecovery: false } as typeof app.vault
  termIds.clear()
})

const tab = (i = 0) => app.tabs[i] as TermTab
const ids = (t: TermTab) => leaves(t.root).map((l) => l.id)

test('opening a host adds a tab and shows it', () => {
  openHost({ id: 'h1', label: 'web', kind: 'ssh', color: '#fff' } as Host)
  expect(app.tabs).toHaveLength(1)
  expect(app.active).toBe(tab().id)
  expect(leaves(tab().root)[0].spec).toEqual({ kind: 'ssh', hostId: 'h1' })
})

test('closing tabs moves to a neighbour, then home', () => {
  for (const t of ['a', 'b', 'c']) openQuick(t)
  const [a, b, c] = app.tabs.map((t) => t.id)
  app.active = b
  closeTab(b)
  expect(app.active).toBe(c)
  closeTab(c)
  expect(app.active).toBe(a)
  closeTab('unknown')
  expect(app.tabs).toHaveLength(1)
  closeTab(a)
  expect(app.active).toBe('home')
})

test('closing a background tab keeps the current one', () => {
  for (const t of ['a', 'b']) openQuick(t)
  const active = app.active
  closeTab(app.tabs[0].id)
  expect(app.active).toBe(active)
})

test('tabs can be reordered, and bad positions are ignored', () => {
  for (const t of ['a', 'b', 'c']) openQuick(t)
  const order = () => app.tabs.map((t) => t.title).join('')
  moveTab(0, 2)
  expect(order()).toBe('bca')
  moveTab(5, 0)
  moveTab(0, -1)
  expect(order()).toBe('bca')
})

test('splitting keeps the original pane, and closing gives the space back', () => {
  openQuick('srv')
  const first = ids(tab())[0]
  splitPane(tab(), first, 'row')
  const second = ids(tab())[1]
  expect(ids(tab())[0]).toBe(first) // a new id would reconnect the running terminal
  expect(tab().focused).toBe(second)
  splitPane(tab(), second, 'col')
  const third = tab().focused
  expect(ids(tab())).toEqual([first, second, third])

  closePane(tab(), third)
  expect(ids(tab())).toEqual([first, second])
  expect(tab().focused).toBe(first)
  closePane(tab(), first)
  expect(tab().root.type).toBe('leaf')
  closePane(tab(), second)
  expect(app.tabs).toHaveLength(0)
})

test('typing goes to the focused pane, or to all when broadcasting', () => {
  const write = vi.fn((id: unknown) => Promise.resolve(id))
  backend.WriteTerm = write
  expect(sendToTerminal('x')).toBe(false)
  openQuick('srv')
  splitPane(tab(), ids(tab())[0], 'row')
  const [a, b] = ids(tab())
  termIds.set(a, 'A').set(b, 'B')
  const sent = () => write.mock.calls.map((c) => c[0]).join('')

  expect(sendToTerminal('x')).toBe(true)
  expect(sent()).toBe('B')
  tab().broadcast = true
  sendToTerminal('x')
  expect(sent()).toBe('BAB')
})

test('settings are kept only when the backend saved them', async () => {
  app.settings = { theme: 'dark', scrollback: 1 } as Settings
  backend.GetTheme = vi.fn(async () => ({ colors: {}, base: 'dark' }))
  backend.SaveSettings = vi.fn(async () => {})
  await saveSettings({ scrollback: 2 })
  expect(app.settings.scrollback).toBe(2)
  backend.SaveSettings = vi.fn(async () => Promise.reject('disk full'))
  await saveSettings({ scrollback: 3 })
  expect(app.settings.scrollback).toBe(2)
  expect(app.toasts.at(-1)).toMatchObject({ text: 'disk full', kind: 'error' })
})

test('everyone waiting for the vault gets the answer', async () => {
  app.vault.exists = true
  const both = Promise.all([requestVault(), requestVault()])
  expect(app.vaultModal).toBe(true)
  app.vault.unlocked = true
  vaultDialogClosed()
  expect(await both).toEqual([true, true])
})

test('dropped files upload at once only when the folder is known', async () => {
  document.elementFromPoint = () => null
  openQuick('srv')
  termIds.set(ids(tab())[0], 'T')
  backend.StartDrop = vi.fn(async () => ['x1'])
  backend.DropConflicts = vi.fn(async () => null)
  const plan = (source: string) => ({ termId: 'T', dest: '/srv', source, names: ['a'], command: 'scp' })

  backend.PrepareDrop = vi.fn(async () => plan('home'))
  await handleDrop(1, 1, ['C:/a'])
  expect(app.drop?.phase).toBe('confirm')
  expect(backend.StartDrop).not.toHaveBeenCalled()

  backend.PrepareDrop = vi.fn(async () => plan('session'))
  await handleDrop(1, 1, ['C:/a'])
  expect(backend.StartDrop).toHaveBeenCalledWith('T', ['C:/a'], '/srv')
  expect(app.drop?.phase).toBe('running')
})

const transfer = (over: Partial<Transfer>) =>
  ({ id: 'x1', sftpId: 'drop-T', direction: 'upload', name: 'big.iso', state: 'running', ...over }) as Transfer
const answer = async (ok: boolean) => {
  await vi.waitFor(() => expect(app.dialog).not.toBeNull())
  const d = app.dialog
  app.dialog = null
  if (d?.kind === 'confirm') d.resolve(ok)
}

test('files are only replaced on the server after asking', async () => {
  openQuick('srv')
  termIds.set(ids(tab())[0], 'T')
  document.elementFromPoint = () => null
  backend.PrepareDrop = vi.fn(async () => ({ termId: 'T', dest: '/srv', source: 'session', names: [], command: '' }))
  backend.DropConflicts = vi.fn(async () => ['big.iso'])
  backend.StartDrop = vi.fn(async () => ['x1'])

  let done = handleDrop(1, 1, ['C:/big.iso'])
  await answer(false)
  await done
  expect(backend.StartDrop).not.toHaveBeenCalled()
  expect(app.drop?.phase).toBe('confirm') // the folder can still be changed

  done = startDrop()
  await answer(true)
  await done
  expect(backend.StartDrop).toHaveBeenCalledOnce()
  expect(app.drop?.phase).toBe('running')
})

test('closing a pane or tab asks first while it is uploading', async () => {
  backend.StopTransfer = vi.fn(async () => {})
  openQuick('srv')
  termIds.set(ids(tab())[0], 'T')
  app.transfers = [transfer({})]

  let done = requestClosePane(tab(), ids(tab())[0])
  await answer(false)
  await done
  expect(app.tabs).toHaveLength(1)
  expect(backend.StopTransfer).not.toHaveBeenCalled()

  done = requestCloseTabs([tab().id])
  await answer(true)
  await done
  expect(app.tabs).toHaveLength(0)
  expect(backend.StopTransfer).toHaveBeenCalledWith('x1') // stopped, not cancelled: it can be resumed
})

test('a file tab asks as well, and closing several tabs asks once', async () => {
  backend.StopTransfer = vi.fn(async () => {})
  app.tabs = ['a', 'b'].map((id) => ({ id, kind: 'sftp' as const, title: id, color: '', hostId: 'h' }))
  sftpIds.set('a', 'S1').set('b', 'S2')
  app.transfers = [transfer({ id: '1', sftpId: 'S1' }), transfer({ id: '2', sftpId: 'S2', state: 'queued' })]
  const done = requestCloseTabs(['a', 'b'])
  await answer(true)
  await done
  expect(app.tabs).toHaveLength(0)
  expect(backend.StopTransfer).toHaveBeenCalledTimes(2)
})

test('finished transfers and other panes do not hold a tab open', async () => {
  openQuick('srv')
  termIds.set(ids(tab())[0], 'T')
  app.transfers = [transfer({ state: 'done' }), transfer({ id: 'x2', sftpId: 'drop-OTHER' })]
  await requestCloseTabs([tab().id])
  expect(app.tabs).toHaveLength(0)
  expect(app.dialog).toBeNull()
})

test('quick connect opens the vault first, because the trusted keys are in it', async () => {
  app.vault = { exists: true, unlocked: false, hasRecovery: false }
  expect(libraryLocked()).toBe(true)
  openQuick('me@srv')
  expect(app.tabs).toHaveLength(0)
  expect(app.vaultModal).toBe(true)
  vaultDialogClosed() // cancelled
  await Promise.resolve()
  expect(app.tabs).toHaveLength(0)

  openQuick('me@srv')
  app.vault.unlocked = true
  vaultDialogClosed()
  await vi.waitFor(() => expect(app.tabs).toHaveLength(1))
})

test('the files of a terminal open for that terminal, and only over SSH', () => {
  openQuick('me@srv')
  const t = tab()
  openPaneFiles(t) // not connected yet
  expect(app.tabs).toHaveLength(1)
  termIds.set(ids(t)[0], 'T')
  openPaneFiles(t)
  expect(app.tabs[1]).toMatchObject({ kind: 'sftp', hostId: '', termId: 'T' })
  openHost({ id: 'h1', label: 'web', kind: 'ssh', color: '' } as Host)
  termIds.set(ids(tab(2))[0], 'U')
  openPaneFiles(tab(2))
  expect(app.tabs[3]).toMatchObject({ kind: 'sftp', hostId: 'h1', termId: 'U' })
})

test('replacing files says where they are', async () => {
  const done = confirmReplace(['a.txt'], 'on this computer')
  await vi.waitFor(() => expect(app.dialog).not.toBeNull())
  expect(app.dialog).toMatchObject({ title: 'Replace it on this computer?' })
  await answer(false)
  expect(await done).toBe(false)
  expect(await confirmReplace([])).toBe(true)
})
