import * as G from '../../wailsjs/go/main/App'
import type * as V from './types2'

export * from './types2'

const x = <R>(p: Promise<unknown>) => p as Promise<R>
const a = (v: unknown) => v as never

export interface UpdateInfo {
  currentVersion: string; latestVersion: string; available: boolean
  releaseName: string; releaseNotes: string; releaseUrl: string; publishedAt: string
  assetName: string; assetSize: number; canInstall: boolean; installNote: string; checked: boolean
}
export interface UpdateSettings { checkOnStartup: boolean }

export interface DevCertRequest {
  commonName: string; sans: string[]; organization: string; validDays: number
  keyType: 'ecdsa-p256' | 'rsa-2048' | 'rsa-4096'; withCa: boolean; outputDir: string
  baseName: string; alias: string; password: string; overwrite: boolean
}
export interface GeneratedFile { kind: 'key' | 'cert' | 'fullchain' | 'caCert' | 'caKey' | 'p12'; path: string }
export interface DevCertResult {
  files: GeneratedFile[] | null; certificate: V.CertSummary; ca: V.CertSummary | null
  verification: V.Pkcs12Verification; warnings: string[] | null
}

/** API de actualizaciones y certificado de pruebas. */
export const apiUpdate = {
  appVersion: () => G.GetAppVersion(),
  getSettings: () => x<UpdateSettings>(G.GetUpdateSettings()),
  setCheckOnStartup: (enabled: boolean) => G.SetUpdateCheckOnStartup(enabled),
  startupCheck: () => x<UpdateInfo>(G.StartupUpdateCheck()),
  check: () => x<UpdateInfo>(G.CheckForUpdate()),
  install: (requestId: string) => G.InstallUpdate(requestId),
  generateDevCert: (r: DevCertRequest) => x<DevCertResult>(G.GenerateDevCertificate(a(r))),
}
