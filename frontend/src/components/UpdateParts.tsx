import {useEffect, useState} from 'react'
import {CheckCircle2, Download, ExternalLink} from 'lucide-react'
import {api, errMsg} from '../api'
import {apiUpdate, type UpdateInfo} from '../api/update'
import {useProgress} from '../hooks/useProgress'
import {BrowserOpenURL} from '../../wailsjs/runtime/runtime'
import {useApp} from '../store'
import {Button, ErrorBanner, Modal, Notice, ProgressBar, fmtBytes} from './ui'

export function openExternal(url: string) {
  try { BrowserOpenURL(url) } catch { /* fuera de Wails (vista previa) */ }
}

/** Notas de la versión: texto plano, acotado y con desplazamiento. */
export function ReleaseNotes({notes}: {notes: string}) {
  const text = notes.trim()
  if (!text) return null
  return (
    <div>
      <p className="mb-1 text-xs font-medium text-muted">Novedades</p>
      <pre tabIndex={0} aria-label="Notas de la versión"
        className="max-h-48 overflow-auto whitespace-pre-wrap break-words rounded-md border border-line bg-surface2 p-3 font-sans text-xs leading-5">
        {text.length > 2000 ? `${text.slice(0, 2000)}…` : text}
      </pre>
    </div>
  )
}

/**
 * Botón de instalación con progreso, reutilizable (aviso de inicio y Ajustes).
 * Solo instala cuando el usuario pulsa; si todo va bien, la app se cierra y se abre sola.
 */
export function UpdateInstaller({info, onBusyChange}: {info: UpdateInfo; onBusyChange?: (busy: boolean) => void}) {
  const {event, start, reset} = useProgress('update:progress')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [finished, setFinished] = useState(false)

  const install = async () => {
    setError(''); setFinished(false); setBusy(true); onBusyChange?.(true)
    const rid = start()
    try {
      await apiUpdate.install(rid)
      setFinished(true) // la app se cerrará y se abrirá la nueva versión
    } catch (e) {
      setError(errMsg(e)); reset(); setBusy(false); onBusyChange?.(false)
    }
  }

  return (
    <div className="space-y-3">
      {info.installNote && <Notice tone={info.canInstall ? 'accent' : 'warn'}>{info.installNote}</Notice>}
      {!busy && info.canInstall && (
        <p className="text-xs text-muted">
          Al instalar, la app descargará la versión {info.latestVersion}{info.assetSize > 0 ? ` (${fmtBytes(info.assetSize)})` : ''}, verificará su integridad,
          se cerrará y se volverá a abrir sola. Guarda tu trabajo antes de continuar.
        </p>
      )}
      {busy && (
        <div aria-live="polite">
          <ProgressBar percent={event?.percent ?? 0} message={finished ? 'Instalado. La app se cerrará y se abrirá sola...' : event?.message || 'Preparando...'} error={event?.error}/>
        </div>
      )}
      <ErrorBanner message={error}/>
      <Button variant="primary" icon={<Download size={15}/>} loading={busy} disabled={!info.canInstall} onClick={install}>
        {error ? 'Reintentar instalación' : 'Instalar ahora'}
      </Button>
    </div>
  )
}

/** Aviso no intrusivo de inicio: solo informa; instala únicamente tras pulsar «Instalar ahora». */
export default function UpdatePrompt() {
  const {updateInfo: info, updatePromptOpen, dismissUpdatePrompt} = useApp()
  const [busy, setBusy] = useState(false)
  if (!updatePromptOpen || !info?.available) return null
  return (
    <Modal title="Hay una nueva versión" onClose={dismissUpdatePrompt} dismissible={!busy} width="max-w-xl"
      footer={!busy && <Button onClick={dismissUpdatePrompt}>Más tarde</Button>}>
      <div className="space-y-4">
        <p className="text-sm">Hay una nueva versión <b>{info.latestVersion}</b> (tienes {info.currentVersion}).</p>
        <ReleaseNotes notes={info.releaseNotes}/>
        {info.releaseUrl && (
          <button type="button" onClick={() => openExternal(info.releaseUrl)} className="inline-flex items-center gap-1 text-sm text-accent hover:underline">
            Ver notas completas <ExternalLink size={13}/>
          </button>
        )}
        <UpdateInstaller info={info} onBusyChange={setBusy}/>
      </div>
    </Modal>
  )
}

const settingLastRunVersion = 'lastRunVersion'
let updatedCheckDone = false

/** Al abrir la primera vez después de actualizar, confirma la versión nueva. Sin red: compara con la última versión ejecutada. */
export function UpdatedNotice() {
  const {appVersion} = useApp()
  const [from, setFrom] = useState('')
  useEffect(() => {
    if (!appVersion || appVersion === 'dev' || appVersion.includes('-') || updatedCheckDone) return
    updatedCheckDone = true
    void (async () => {
      try {
        const prev = (await api.getSettings())[settingLastRunVersion] ?? ''
        if (prev && prev !== appVersion) setFrom(prev)
        if (prev !== appVersion) await api.setSetting(settingLastRunVersion, appVersion)
      } catch { /* sin aviso si no se puede leer o guardar el ajuste */ }
    })()
  }, [appVersion])
  if (!from) return null
  const notesUrl = `https://github.com/AndresCardenas29/dbmanager/releases/tag/v${appVersion}`
  return (
    <Modal title="Actualización completada" onClose={() => setFrom('')}
      footer={<>
        <Button icon={<ExternalLink size={15}/>} onClick={() => openExternal(notesUrl)}>Ver novedades</Button>
        <Button variant="primary" onClick={() => setFrom('')}>Entendido</Button>
      </>}>
      <div className="flex items-start gap-3">
        <CheckCircle2 size={22} className="mt-0.5 shrink-0 text-emerald-500" aria-hidden/>
        <p>Andres Tools se actualizó de la versión <b>{from}</b> a la <b>{appVersion}</b>.</p>
      </div>
    </Modal>
  )
}
