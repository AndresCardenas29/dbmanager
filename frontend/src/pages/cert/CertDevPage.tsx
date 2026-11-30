import {useState} from 'react'
import {FileBadge, FolderOpen} from 'lucide-react'
import {api, errMsg} from '../../api'
import {apiUpdate, type DevCertResult, type GeneratedFile} from '../../api/update'
import {useToast} from '../../components/Toast'
import {CertLine, VerificationPanel} from '../../components/CertParts'
import {Button, Card, Checkbox, CopyButton, ErrorBanner, Field, Input, Notice, PageHeader, PasswordInput, Select} from '../../components/ui'

const KIND: Record<GeneratedFile['kind'], string> = {
  key: 'Llave privada', cert: 'Certificado', fullchain: 'Cadena completa', caCert: 'Certificado de la CA', caKey: 'Llave de la CA', p12: 'Keystore .p12',
}
const DEFAULT_SANS = 'localhost\n127.0.0.1\n::1'

export default function CertDevPage() {
  const toast = useToast()
  const [cn, setCn] = useState('localhost')
  const [sans, setSans] = useState(DEFAULT_SANS)
  const [org, setOrg] = useState('Andres Tools Dev')
  const [days, setDays] = useState('365')
  const [keyType, setKeyType] = useState<'ecdsa-p256' | 'rsa-2048' | 'rsa-4096'>('ecdsa-p256')
  const [withCa, setWithCa] = useState(false)
  const [dir, setDir] = useState('')
  const [base, setBase] = useState('')
  const [alias, setAlias] = useState('')
  const [pw, setPw] = useState('')
  const [overwrite, setOverwrite] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [result, setResult] = useState<DevCertResult | null>(null)

  const cnTrim = cn.trim()
  const baseName = base.trim() || (cnTrim.replace(/[^A-Za-z0-9._-]+/g, '_').replace(/^[_.]+|[_.]+$/g, '') || 'localhost')
  const daysNum = Number(days)
  const daysOk = Number.isInteger(daysNum) && daysNum >= 1 && daysNum <= 825
  const pwOk = [...pw].length >= 6
  const ready = cnTrim && daysOk && pwOk && dir

  const pick = async () => {
    try { const d = await api.pickDirectory('Carpeta de salida del certificado'); if (d) setDir(d) } catch (e) { toast.error(e) }
  }
  const run = async () => {
    setBusy(true); setError(''); setResult(null)
    try {
      const list = sans.split(/[\n,]+/).map(s => s.trim()).filter(Boolean)
      const r = await apiUpdate.generateDevCert({
        commonName: cnTrim, sans: list, organization: org.trim(), validDays: daysNum, keyType, withCa,
        outputDir: dir, baseName: base.trim(), alias: alias.trim(), password: pw, overwrite,
      })
      setResult(r); toast.success('Certificado de pruebas generado.')
    } catch (e) { setError(errMsg(e)); toast.error(e) } finally { setBusy(false) }
  }

  return (
    <div className="mx-auto max-w-4xl">
      <PageHeader title="Certificado de pruebas" subtitle="Genera un certificado TLS autofirmado (o firmado por una CA propia) para tu entorno de desarrollo."/>
      <div className="space-y-4">
        <Notice tone="warn"><b>Solo para desarrollo y pruebas; no usar en producción.</b> Los navegadores no confiarán en él salvo que instales la CA o el certificado en ese equipo.</Notice>

        <Card title="1. Identidad">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Nombre común (CN)">{id => <Input id={id} value={cn} onChange={e => setCn(e.target.value)} placeholder="localhost"/>}</Field>
            <Field label="Organización">{id => <Input id={id} value={org} onChange={e => setOrg(e.target.value)}/>}</Field>
            <Field className="sm:col-span-2" label="Nombres alternativos (SAN)" hint="Uno por línea: dominios o IP. El nombre común se añade si falta.">
              {id => <textarea id={id} rows={4} value={sans} onChange={e => setSans(e.target.value)} spellCheck={false}
                className="w-full rounded-md border border-line bg-surface px-3 py-2 font-mono text-sm"/>}
            </Field>
          </div>
        </Card>

        <Card title="2. Criptografía y vigencia">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Tipo de llave">
              {id => <Select id={id} value={keyType} onChange={e => setKeyType(e.target.value as typeof keyType)}>
                <option value="ecdsa-p256">ECDSA P-256 (recomendado)</option><option value="rsa-2048">RSA 2048</option><option value="rsa-4096">RSA 4096 (más lento)</option></Select>}
            </Field>
            <Field label="Días de validez" hint="Entre 1 y 825." error={days && !daysOk ? 'Debe ser un número entre 1 y 825.' : ''}>
              {id => <Input id={id} inputMode="numeric" value={days} onChange={e => setDays(e.target.value)}/>}
            </Field>
          </div>
          <div className="mt-4">
            <Checkbox checked={withCa} onChange={e => setWithCa(e.target.checked)} label="Crear también una CA de desarrollo"
              hint="Se crea una autoridad certificadora propia que firma el certificado. Instala solo el archivo «-ca.crt» como de confianza en el equipo de pruebas y todos los certificados que firme serán aceptados. Guarda la llave de la CA en un lugar seguro."/>
          </div>
        </Card>

        <Card title="3. Archivos de salida">
          <div className="space-y-4">
            <Field label="Carpeta de salida">
              {id => <div className="flex gap-2"><Input id={id} readOnly value={dir} placeholder="Ninguna carpeta seleccionada"/>
                <Button icon={<FolderOpen size={15}/>} onClick={pick}>Elegir</Button></div>}
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Nombre base" hint={`Vacío = «${baseName}». Genera ${baseName}.key, .crt y .p12.`}>{id => <Input id={id} value={base} onChange={e => setBase(e.target.value)} placeholder={baseName}/>}</Field>
              <Field label="Alias del .p12" hint="Vacío = el nombre base.">{id => <Input id={id} value={alias} onChange={e => setAlias(e.target.value)} placeholder={baseName}/>}</Field>
              <Field label="Contraseña del .p12" hint="Mínimo 6 caracteres.">{id => <PasswordInput id={id} value={pw} onChange={setPw}/>}</Field>
            </div>
            <Checkbox checked={overwrite} onChange={e => setOverwrite(e.target.checked)} label="Sobrescribir archivos existentes" hint="Si no, se rechaza la operación cuando algún archivo ya existe."/>
            <ErrorBanner message={error}/>
            <Button variant="primary" icon={<FileBadge size={15}/>} loading={busy} disabled={!ready} onClick={run}>Generar certificado</Button>
            {!ready && <p className="text-xs text-muted">Faltan: {[!cnTrim && 'nombre común', !daysOk && 'días válidos', !dir && 'carpeta de salida', !pwOk && 'contraseña'].filter(Boolean).join(', ')}.</p>}
          </div>
        </Card>

        {result && (
          <>
            <Card title="Archivos generados">
              <ul className="divide-y divide-line">
                {(result.files ?? []).map(f => (
                  <li key={f.path} className="flex items-center justify-between gap-3 py-2">
                    <div className="min-w-0"><p className="text-xs font-medium text-muted">{KIND[f.kind] ?? f.kind}</p>
                      <code className="block break-all font-mono text-xs">{f.path}</code></div>
                    <CopyButton text={f.path} label="Copiar ruta"/>
                  </li>
                ))}
              </ul>
              {(result.warnings ?? []).length > 0 && <div className="mt-3 space-y-2">{(result.warnings ?? []).map(w => <Notice key={w} tone="warn">{w}</Notice>)}</div>}
            </Card>
            <Card title="Certificado">
              <div className="space-y-3">
                <CertLine c={result.certificate}/>
                {result.ca && <div className="border-t border-line pt-3"><p className="mb-1 text-xs font-semibold uppercase text-muted">CA de desarrollo</p><CertLine c={result.ca}/></div>}
              </div>
            </Card>
            <VerificationPanel v={result.verification} expectedAlias={alias.trim() || baseName} warnings={null}/>
          </>
        )}
      </div>
    </div>
  )
}
