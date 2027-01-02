// The Go methods the UI can call (every exported method of App in api_*.go), with the UI's own types.
// The check at the bottom fails the type check when this no longer matches the generated bindings.
import type * as Generated from '../../wailsjs/go/main/App'
import type {
  CloudInstance,
  DropPlan,
  ExportInfo,
  FileEntry,
  FontFile,
  ForwardState,
  Group,
  Host,
  HostIssue,
  KeyInfo,
  KnownHost,
  PromptAnswer,
  RecoveryFile,
  RemovableDrive,
  SecurityKeyStatus,
  SerialConfig,
  Settings,
  Shell,
  Snippet,
  State,
  Theme,
  ThemeInfo,
  Transfer,
  UpdateStatus,
  VaultStatus,
} from './types'

/** Lists are null when Go returns an empty (nil) slice. */
export interface Backend {
  AnswerPrompt(id: string, ans: PromptAnswer): Promise<void>
  CancelSecurityKey(): Promise<void>
  CancelTransfer(id: string): Promise<void>
  StopTransfer(id: string): Promise<void>
  RetryTransfer(id: string, sftpID: string): Promise<void>
  UploadConflicts(id: string, locals: string[], dir: string): Promise<string[] | null>
  DownloadConflicts(remotes: string[], dir: string): Promise<string[] | null>
  DownloadCommand(id: string, remotes: string[], folders: boolean, dir: string): Promise<string>
  DropConflicts(termID: string, paths: string[], dest: string): Promise<string[] | null>
  ChangeVaultPassword(oldPw: string, newPw: string): Promise<void>
  CheckHosts(): Promise<Record<string, HostIssue[]> | null>
  ClearFinishedTransfers(): Promise<void>
  ClipboardGet(): Promise<string>
  ClipboardSet(s: string): Promise<void>
  CloseTerm(id: string): Promise<void>
  CloudCredentials(provider: string): Promise<Record<string, string> | null>
  CreateRecoveryKey(): Promise<string>
  CreateVault(master: string): Promise<void>
  DeleteGroup(id: string): Promise<void>
  DeleteHost(id: string): Promise<void>
  DeleteKey(id: string): Promise<void>
  DeleteSnippet(id: string): Promise<void>
  DeleteTheme(name: string): Promise<void>
  DeployKey(keyID: string, hostID: string): Promise<void>
  DuplicateHost(id: string): Promise<Host>
  FindRecoveryFiles(): Promise<RecoveryFile[] | null>
  ForgetKnownHost(host: string, port: number): Promise<void>
  GenerateKey(kind: string, bits: number, name: string, passphrase: string): Promise<KeyInfo>
  GenerateSecurityKey(name: string, alg: string, resident: boolean, application: string): Promise<KeyInfo>
  GetState(): Promise<State>
  GetTheme(name: string): Promise<Theme>
  HasHostPassword(hostID: string): Promise<boolean>
  ImportCloud(list: CloudInstance[], username: string, groupID: string): Promise<number>
  ImportFont(): Promise<string>
  ImportKey(name: string, pemText: string, path: string, passphrase: string): Promise<KeyInfo>
  ImportSSHConfig(file: string): Promise<number>
  ImportTheme(): Promise<string>
  KnownHosts(): Promise<KnownHost[] | null>
  ListCloud(provider: string, creds: Record<string, string>, save: boolean): Promise<CloudInstance[] | null>
  ListFonts(): Promise<FontFile[] | null>
  ListForwards(): Promise<ForwardState[] | null>
  ListKeys(): Promise<KeyInfo[] | null>
  ListSerialPorts(): Promise<string[] | null>
  ListShells(): Promise<Shell[] | null>
  ListThemes(): Promise<ThemeInfo[] | null>
  LocalDelete(ps: string[]): Promise<void>
  LocalDrives(): Promise<string[] | null>
  LocalHome(): Promise<string>
  LocalList(dir: string): Promise<FileEntry[] | null>
  LocalMkdir(p: string): Promise<void>
  LocalParent(dir: string): Promise<string>
  LocalRename(from: string, to: string): Promise<void>
  LockVault(): Promise<void>
  LogsFolder(): Promise<string>
  OpenDataFolder(): Promise<void>
  OpenFontsFolder(): Promise<void>
  OpenLocal(shellID: string, cols: number, rows: number): Promise<string>
  OpenLogsFolder(): Promise<void>
  OpenQuick(target: string, cols: number, rows: number): Promise<string>
  OpenSSH(hostID: string, cols: number, rows: number): Promise<string>
  OpenSerialPort(cfg: SerialConfig, cols: number, rows: number): Promise<string>
  OpenThemesFolder(): Promise<void>
  OpenURL(u: string): Promise<void>
  PickFiles(): Promise<string[] | null>
  PickFolder(): Promise<string>
  PickKeyFile(): Promise<string>
  PickRecoveryFile(): Promise<string>
  PickSSHConfig(): Promise<string>
  PrepareDrop(termID: string, paths: string[]): Promise<DropPlan>
  ReadRecoveryFile(path: string): Promise<string>
  RecoverVault(code: string, newMaster: string): Promise<void>
  RememberVault(on: boolean): Promise<void>
  RemovableDrives(): Promise<RemovableDrive[] | null>
  RemoveRecoveryKey(): Promise<void>
  RenameKey(id: string, name: string): Promise<void>
  RepairImportedHosts(): Promise<number>
  ResetVault(): Promise<void>
  ResizeTerm(id: string, cols: number, rows: number): Promise<void>
  SaveGroup(g: Group): Promise<Group>
  SaveHost(h: Host): Promise<Host>
  SaveRecoveryFile(code: string, dir: string): Promise<string>
  SaveSettings(s: Settings): Promise<void>
  SaveSnippet(s: Snippet): Promise<Snippet>
  SaveTheme(name: string, raw: string): Promise<void>
  ScpCommand(termID: string, paths: string[], dest: string): Promise<string>
  SecurityKeyStatus(): Promise<SecurityKeyStatus>
  SetHostPassword(hostID: string, pw: string): Promise<void>
  SftpChmod(id: string, p: string, mode: number): Promise<void>
  SftpClose(id: string): Promise<void>
  SftpDelete(id: string, ps: string[]): Promise<void>
  SftpDownload(id: string, remotes: string[], dir: string): Promise<string[] | null>
  SftpList(id: string, dir: string): Promise<FileEntry[] | null>
  SftpMkdir(id: string, p: string): Promise<void>
  SftpOpen(hostID: string): Promise<Record<string, string>>
  SftpOpenTerm(termID: string): Promise<Record<string, string>>
  SftpReadText(id: string, p: string): Promise<string>
  SftpRealPath(id: string, p: string): Promise<string>
  SftpRename(id: string, from: string, to: string): Promise<void>
  SftpUpload(id: string, locals: string[], dir: string): Promise<string[] | null>
  SftpWriteText(id: string, p: string, c: string): Promise<void>
  StartDrop(termID: string, paths: string[], dest: string): Promise<string[] | null>
  StartForward(hostID: string, fwdID: string): Promise<void>
  StopForward(hostID: string, fwdID: string): Promise<void>
  TermState(id: string): Promise<string>
  TestHost(id: string): Promise<string>
  ThemeRaw(name: string): Promise<string>
  ThemeTemplate(): Promise<string>
  Transfers(): Promise<Transfer[] | null>
  UnlockVault(master: string): Promise<void>
  UpdateStatus(): Promise<UpdateStatus>
  CheckForUpdates(): Promise<UpdateStatus>
  ExportData(password: string): Promise<string>
  PickImportFile(): Promise<string>
  ImportNeedsPassword(path: string): Promise<boolean>
  ReadExport(path: string, password: string): Promise<ExportInfo>
  ImportData(path: string, password: string, settings: boolean): Promise<ExportInfo>
  RestartToUpdate(): Promise<void>
  VaultStatus(): Promise<VaultStatus>
  WriteTerm(id: string, data: string): Promise<void>
}

type ParamCount<T> = { [K in keyof T]: T[K] extends (...args: infer A) => unknown ? A['length'] : never }
type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false
type MustBeTrue<T extends true> = T
export type MatchesBindings = MustBeTrue<Same<ParamCount<Backend>, ParamCount<typeof Generated>>>
