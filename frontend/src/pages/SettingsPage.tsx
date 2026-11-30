import {useEffect, useState} from 'react'
import {ExternalLink, FolderOpen, RefreshCw, Save} from 'lucide-react'
import {api, errMsg} from '../api'
import {apiUpdate} from '../api/update'
import {openExternal, ReleaseNotes, UpdateInstaller} from '../components/UpdateParts'
import {useApp} from '../store'
import {useAsync} from '../hooks/useAsync'
import {useToast} from '../components/Toast'
import {Button, Card, Checkbox, ErrorBanner, Field, Input, Notice, PageHeader, PasswordInput, Select, Spinner, Table, Td, Th} from '../components/ui'
import type {ThemePref} from '../hooks/useTheme'

// Usuario root predeterminado: el administrador que Andres Tools crea en cada servicio nuevo.
function RootDefaultsCard() {
  const toast = useToast()
  const defs = useAsync(() => api.getRootDefaults(), [])
  const [user, setUser] = useState('')
  const [pw, setPw] = useState('')
  const [pw2, setPw2] = useState('')
  const [saving, setSaving] = useState(false)
  useEffect(() => { if (defs.data) setUser(defs.data.user) }, [defs.data])
  const mismatch = pw !== pw2

  const save = async () => {
    setSaving(true)
    try { await api.setRootDefaults(user.trim(), pw); toast.success('Usuario root predeterminado guardado.'); setPw(''); setPw2(''); await defs.reload() }
    catch (e) { toast.error(e) } finally { setSaving(false) }
  }
  return (
    <Card title="Usuario root predeterminado">
      <p className="mb-3 text-sm text-muted">
        Al crear un servicio, Andres Tools crea este usuario como administrador total y lo usa para gestionarlo (usuarios, bases y permisos).
        Solo afecta a los servicios nuevos; para uno existente, usa la pestaña Configuración del servidor.
      </p>
      <ErrorBanner message={defs.error} onRetry={() => void defs.reload()}/>
      {defs.data?.passwordIsDefault && <div className="mb-3"><Notice tone="warn">La contraseña sigue siendo la predeterminada («root»). Cámbiala si el servicio será accesible desde la red.</Notice></div>}
      <form className="grid gap-4 sm:grid-cols-3" onSubmit={e => { e.preventDefault(); if (!mismatch && user.trim()) void save() }}>
        <Field label="Usuario">{id => <Input id={id} value={user} autoComplete="off" onChange={e => setUser(e.target.value)}/>}</Field>
        <Field label="Nueva contraseña" hint="Vacía = conservar la actual.">{id => <PasswordInput id={id} value={pw} onChange={setPw}/>}</Field>
        <Field label="Confirmar contraseña" error={pw2 && mismatch ? 'No coinciden.' : ''}>{id => <PasswordInput id={id} value={pw2} onChange={setPw2}/>}</Field>
        <div className="flex justify-end sm:col-span-3">
          <Button type="submit" variant="primary" icon={<Save size={15}/>} loading={saving} disabled={mismatch || !user.trim()}>Guardar</Button>
        </div>
      </form>
    </Card>
  )
}

function UpdatesCard() {
  const toast = useToast()
  const {appVersion, updateInfo: info, setUpdateInfo} = useApp()
  const cfg = useAsync(() => apiUpdate.getSettings(), [])
  const [onStart, setOnStart] = useState(true)
  const [checking, setChecking] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => { if (cfg.data) setOnStart(cfg.data.checkOnStartup) }, [cfg.data])

  const toggle = async (v: boolean) => {
    setOnStart(v)
    try { await apiUpdate.setCheckOnStartup(v); toast.success(v ? 'Se buscarán actualizaciones al iniciar.' : 'No se buscarán actualizaciones al iniciar.') }
    catch (e) { setOnStart(!v); toast.error(e) }
  }
  const check = async () => {
    setChecking(true); setError('')
    try { setUpdateInfo(await apiUpdate.check()) } catch (e) { setError(errMsg(e)) } finally { setChecking(false) }
  }

  return (
    <Card title="Actualizaciones">
      <div className="space-y-4">
        <p className="text-sm">Versión actual: <b>{appVersion || info?.currentVersion || '...'}</b></p>
        <ErrorBanner message={cfg.error} onRetry={() => void cfg.reload()}/>
        <Checkbox checked={onStart} onChange={e => void toggle(e.target.checked)} label="¿Buscar actualizaciones al iniciar?"
          hint="Se consulta una sola vez al abrir la app. Nunca se instala nada sin tu confirmación."/>
        <div><Button icon={<RefreshCw size={15}/>} loading={checking} onClick={check}>Buscar actualización</Button></div>
        <ErrorBanner message={error}/>
        {info?.checked && !checking && (info.available ? (
          <div className="space-y-3 rounded-md border border-line p-3">
            <p className="text-sm">Hay una nueva versión <b>{info.latestVersion}</b> (tienes {info.currentVersion}).</p>
            <ReleaseNotes notes={info.releaseNotes}/>
            {info.releaseUrl && (
              <button type="button" onClick={() => openExternal(info.releaseUrl)} className="inline-flex items-center gap-1 text-sm text-accent hover:underline">
                Ver notas de la versión <ExternalLink size={13}/>
              </button>
            )}
            <UpdateInstaller info={info}/>
          </div>
        ) : <Notice tone="accent">Ya tienes la última versión ({info.currentVersion}).</Notice>)}
        {info && !info.checked && !info.available && <p className="text-xs text-muted">{info.installNote || 'Aún no se ha consultado si hay una versión nueva.'}</p>}
      </div>
    </Card>
  )
}

export default function SettingsPage() {
  const toast = useToast()
  const {theme, setTheme} = useApp()
  const settings = useAsync(() => api.getSettings(), [])
  const [dir, setDir] = useState('')
  const [saving, setSaving] = useState(false)

  useEffect(() => { if (settings.data) setDir(settings.data.defaultBackupDir ?? '') }, [settings.data])

  const pick = async () => {
    try { const d = await api.pickDirectory('Carpeta predeterminada para backups'); if (d) setDir(d) } catch (e) { toast.error(e) }
  }
  const save = async () => {
    setSaving(true)
    try { await api.setSetting('defaultBackupDir', dir.trim()); toast.success('Ajuste guardado.'); await settings.reload() }
    catch (e) { toast.error(e) } finally { setSaving(false) }
  }
  const entries = Object.entries(settings.data ?? {}).sort(([a], [b]) => a.localeCompare(b))

  return (
    <div className="mx-auto max-w-3xl">
      <PageHeader title="Ajustes"/>
      <div className="space-y-4">
        <Card title="Apariencia">
          <Field label="Tema">
            {id => <Select id={id} value={theme} onChange={e => setTheme(e.target.value as ThemePref)} className="max-w-xs">
              <option value="system">Automático (según el sistema)</option><option value="light">Claro</option><option value="dark">Oscuro</option></Select>}
          </Field>
        </Card>
        <UpdatesCard/>
        <Card title="Backups">
          <Field label="Carpeta predeterminada para backups" hint="Se propone al crear un backup. Vacío = la última carpeta usada.">
            {id => <div className="flex gap-2">
              <Input id={id} value={dir} onChange={e => setDir(e.target.value)} placeholder="Sin definir"/>
              <Button icon={<FolderOpen size={15}/>} onClick={pick}>Elegir</Button>
              <Button variant="primary" icon={<Save size={15}/>} loading={saving} onClick={save}>Guardar</Button>
            </div>}
          </Field>
        </Card>
        <RootDefaultsCard/>
        <Card title="Todos los ajustes guardados">
          <ErrorBanner message={settings.error} onRetry={() => void settings.reload()}/>
          {settings.loading && !settings.data && <Spinner/>}
          {settings.data && entries.length === 0 && <p className="text-sm text-muted">No hay ajustes guardados todavía.</p>}
          {entries.length > 0 && (
            <Table>
              <thead><tr><Th>Clave</Th><Th>Valor</Th></tr></thead>
              <tbody>{entries.map(([k, v]) => <tr key={k}><Td className="font-mono text-xs">{k}</Td><Td className="break-all font-mono text-xs">{v}</Td></tr>)}</tbody>
            </Table>
          )}
        </Card>
      </div>
    </div>
  )
}
