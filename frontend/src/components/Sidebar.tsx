import {useCallback, useState} from 'react'
import {Bot, ChevronDown, ChevronRight, Database, FileBadge, FileKey, FolderSync, Globe, History, Home, Import, ListChecks, Monitor, Moon, Plus, Settings, ShieldCheck, Sun, ArrowUpCircle} from 'lucide-react'
import brand from '../assets/brand.png'
import type {ReactNode} from 'react'
import {useApp} from '../store'
import {Badge, cx, engineLabel, IconButton} from './ui'
import type {ServerState} from '../api'

const dot: Record<ServerState, {cls: string; label: string}> = {
  running: {cls: 'bg-success', label: 'En ejecución'},
  stopped: {cls: 'bg-muted', label: 'Detenido'},
  missing: {cls: 'bg-danger', label: 'Contenedor no encontrado'},
  remote: {cls: 'bg-accent', label: 'Remoto'},
}

export function StatusDot({state}: {state?: ServerState}) {
  const d = state ? dot[state] : undefined
  return <span role="img" aria-label={d?.label ?? 'Desconocido'} title={d?.label ?? 'Comprobando...'}
    className={cx('inline-block h-2.5 w-2.5 shrink-0 rounded-full', d?.cls ?? 'bg-line')}/>
}

export const EngineBadge = ({engine}: {engine: string}) =>
  <Badge tone={engine === 'mssql' ? 'warn' : 'accent'}>{engineLabel(engine)}</Badge>

const FOCUS = 'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent'
const STORE_KEY = 'andres-tools.sidebar.collapsed'

function loadCollapsed(): Record<string, boolean> {
  try { const v = JSON.parse(localStorage.getItem(STORE_KEY) ?? '{}'); return v && typeof v === 'object' ? v : {} } catch { return {} }
}

function NavBtn({active, onClick, icon, children, className}: {active?: boolean; onClick: () => void; icon: ReactNode; children: ReactNode; className?: string}) {
  return (
    <button onClick={onClick} aria-current={active ? 'page' : undefined}
      className={cx('flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-left text-sm', FOCUS,
        active ? 'bg-accent/10 font-medium text-accent' : 'text-fg hover:bg-surface2', className)}>
      <span className="shrink-0">{icon}</span><span className="min-w-0 flex-1 truncate">{children}</span>
    </button>
  )
}

/** Sección plegable con contador; el contenido queda sangrado bajo una guía vertical. */
function Section({id, icon, title, count, open, onToggle, hasActive, children}: {
  id: string; icon: ReactNode; title: string; count?: number; open: boolean; onToggle: () => void; hasActive: boolean; children: ReactNode
}) {
  return (
    <section className="mt-3">
      <button type="button" onClick={onToggle} aria-expanded={open} aria-controls={`sb-${id}`}
        className={cx('flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-left hover:bg-surface2', FOCUS)}>
        <span className="text-accent">{icon}</span>
        <span className={cx('flex-1 text-xs font-semibold uppercase tracking-wider', hasActive && !open ? 'text-accent' : 'text-fg')}>{title}</span>
        {count !== undefined && <span className="rounded-full bg-surface2 px-1.5 py-0.5 text-[11px] font-medium leading-none text-muted" aria-label={`${count} elementos`}>{count}</span>}
        {open ? <ChevronDown size={14} className="text-muted"/> : <ChevronRight size={14} className="text-muted"/>}
      </button>
      {open && <div id={`sb-${id}`} className="ml-4 mt-1 space-y-0.5 border-l border-line pl-2">{children}</div>}
    </section>
  )
}

function SubLabel({children}: {children: ReactNode}) {
  return <h3 className="px-2.5 pb-0.5 pt-2 text-[11px] font-semibold uppercase tracking-wider text-muted">{children}</h3>
}

export default function Sidebar() {
  const {view, go, servers, serversLoaded, statuses, sftpServices, sftpStatuses, theme, setTheme, appVersion, updateInfo} = useApp()
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>(loadCollapsed)
  const toggle = useCallback((k: string) => setCollapsed(c => {
    const n = {...c, [k]: !c[k]}
    try { localStorage.setItem(STORE_KEY, JSON.stringify(n)) } catch { /* almacenamiento no disponible */ }
    return n
  }), [])
  const locals = servers.filter(s => s.mode === 'local')
  const remotes = servers.filter(s => s.mode === 'remote')
  const selected = view.page === 'server' ? view.id : -1
  const selSftp = view.page === 'sftp' ? view.id : -1
  const certPages = ['certP12', 'certDev', 'certVerify', 'certHistory']
  const dbPages = ['new', 'import', 'remote', 'server']
  const sftpPages = ['sftpNew', 'sftpImport', 'sftp']

  const group = (title: string, list: typeof servers) => (
    <div>
      <SubLabel>{title}</SubLabel>
      {list.length === 0
        ? <p className="px-2.5 py-1 text-xs text-muted">{serversLoaded ? 'Ninguno todavía' : 'Cargando...'}</p>
        : list.map(s => (
          <button key={s.id} onClick={() => go({page: 'server', id: s.id})} aria-current={selected === s.id ? 'page' : undefined}
            className={cx('flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-left', FOCUS, selected === s.id ? 'bg-accent/10' : 'hover:bg-surface2')}>
            <StatusDot state={s.mode === 'remote' ? 'remote' : statuses[s.id]?.state}/>
            <span className="min-w-0 flex-1">
              <span className={cx('block truncate text-sm font-medium', selected === s.id && 'text-accent')}>{s.name}</span>
              <span className="block truncate text-xs text-muted">{s.host || 'localhost'}:{s.port}</span>
            </span>
            <EngineBadge engine={s.engine}/>
          </button>
        ))}
    </div>
  )

  const next = theme === 'dark' ? 'light' : theme === 'light' ? 'system' : 'dark'
  const updateAvailable = !!updateInfo?.available
  return (
    <aside className="flex h-full w-72 shrink-0 flex-col border-r border-line bg-surface">
      <div className="flex shrink-0 items-center justify-between border-b border-line px-4 py-3">
        <button onClick={() => go({page: 'home'})} className={cx('flex items-center gap-2 rounded-md font-semibold', FOCUS)}>
          <img src={brand} alt="" className="h-[22px] w-[22px] rounded-full"/> Andres Tools
        </button>
        <IconButton label={`Tema: ${theme === 'system' ? 'automático' : theme === 'dark' ? 'oscuro' : 'claro'} (cambiar)`}
          onClick={() => setTheme(next)}>
          {theme === 'dark' ? <Moon size={16}/> : theme === 'light' ? <Sun size={16}/> : <Monitor size={16}/>}
        </IconButton>
      </div>
      <nav className="min-h-0 flex-1 overflow-y-auto px-2 py-2" aria-label="Secciones">
        <NavBtn active={view.page === 'home'} onClick={() => go({page: 'home'})} icon={<Home size={16}/>}>Inicio</NavBtn>

        <Section id="db" icon={<Database size={15}/>} title="Bases de datos" count={servers.length} open={!collapsed.db} onToggle={() => toggle('db')} hasActive={dbPages.includes(view.page)}>
          {group('Locales', locals)}{group('Remotos', remotes)}
          <div className="mt-1 border-t border-line pt-1">
            <NavBtn active={view.page === 'new'} onClick={() => go({page: 'new'})} icon={<Plus size={16}/>}>Nuevo servicio</NavBtn>
            <NavBtn active={view.page === 'import'} onClick={() => go({page: 'import'})} icon={<Import size={16}/>}>Importar contenedor</NavBtn>
            <NavBtn active={view.page === 'remote'} onClick={() => go({page: 'remote'})} icon={<Globe size={16}/>}>Conectar servidor remoto</NavBtn>
          </div>
        </Section>

        <Section id="sftp" icon={<FolderSync size={15}/>} title="SFTP" count={sftpServices.length} open={!collapsed.sftp} onToggle={() => toggle('sftp')} hasActive={sftpPages.includes(view.page)}>
          {sftpServices.length === 0
            ? <p className="px-2.5 py-1 text-xs text-muted">Ningún servicio SFTP</p>
            : sftpServices.map(s => (
              <button key={s.id} onClick={() => go({page: 'sftp', id: s.id})} aria-current={selSftp === s.id ? 'page' : undefined}
                className={cx('flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-left', FOCUS, selSftp === s.id ? 'bg-accent/10' : 'hover:bg-surface2')}>
                <StatusDot state={sftpStatuses[s.id]?.state}/>
                <span className="min-w-0 flex-1">
                  <span className={cx('block truncate text-sm font-medium', selSftp === s.id && 'text-accent')}>{s.name}</span>
                  <span className="block truncate text-xs text-muted">{s.host || 'localhost'}:{s.port}</span>
                </span>
                {s.mode === 'external' && <Badge>externo</Badge>}
              </button>
            ))}
          <div className="mt-1 border-t border-line pt-1">
            <NavBtn active={view.page === 'sftpNew'} onClick={() => go({page: 'sftpNew'})} icon={<Plus size={16}/>}>Nuevo servicio SFTP</NavBtn>
            <NavBtn active={view.page === 'sftpImport'} onClick={() => go({page: 'sftpImport'})} icon={<Import size={16}/>}>Importar contenedor SFTP</NavBtn>
          </div>
        </Section>

        <Section id="cert" icon={<FileKey size={15}/>} title="Certificados" count={4} open={!collapsed.cert} onToggle={() => toggle('cert')} hasActive={certPages.includes(view.page)}>
          <NavBtn active={view.page === 'certP12'} onClick={() => go({page: 'certP12'})} icon={<FileKey size={16}/>}>Generar .p12</NavBtn>
          <NavBtn active={view.page === 'certDev'} onClick={() => go({page: 'certDev'})} icon={<FileBadge size={16}/>}>Certificado de pruebas</NavBtn>
          <NavBtn active={view.page === 'certVerify'} onClick={() => go({page: 'certVerify'})} icon={<ShieldCheck size={16}/>}>Verificar .p12</NavBtn>
          <NavBtn active={view.page === 'certHistory'} onClick={() => go({page: 'certHistory'})} icon={<ListChecks size={16}/>}>Historial</NavBtn>
        </Section>
      </nav>
      <div className="shrink-0 space-y-0.5 border-t border-line p-2">
        <NavBtn active={view.page === 'mcp'} onClick={() => go({page: 'mcp'})} icon={<Bot size={16}/>}>MCP</NavBtn>
        <NavBtn active={view.page === 'history'} onClick={() => go({page: 'history'})} icon={<History size={16}/>}>Historial</NavBtn>
        <NavBtn active={view.page === 'settings'} onClick={() => go({page: 'settings'})} icon={<Settings size={16}/>}>Ajustes</NavBtn>
      </div>
      <div className="shrink-0 space-y-1.5 border-t border-line px-4 py-2 text-[11px] text-muted">
        <div className="flex items-center justify-between gap-2">
          <span>{appVersion ? (appVersion === 'dev' ? 'Versión de desarrollo' : `Versión ${appVersion}`) : ' '}</span>
          {updateAvailable && (
            <button onClick={() => go({page: 'settings'})} title={`Nueva versión ${updateInfo?.latestVersion}: ir a Ajustes`}
              className={cx('inline-flex items-center gap-1 rounded', FOCUS)}>
              <Badge tone="accent"><ArrowUpCircle size={11} className="mr-1"/>Actualización disponible</Badge>
            </button>
          )}
        </div>
        <p className="text-center">Creado por <span className="font-medium text-fg">Andres Cardenas</span></p>
      </div>
    </aside>
  )
}
