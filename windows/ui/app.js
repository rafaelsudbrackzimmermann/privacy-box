'use strict'
const $ = id => document.getElementById(id)
let closed = false, waiting = false, rev = 0

function formatBytes(n) {
  if (n < 1024) return n + ' bytes'
  if (n < 1024 * 1024) return (n / 1024).toLocaleString('pt-BR', { maximumFractionDigits: 1 }) + ' KB'
  return (n / (1024 * 1024)).toLocaleString('pt-BR', { maximumFractionDigits: 1 }) + ' MB'
}

function render(s) {
  const ready = s.phase === 'ready'
  const starting = s.phase === 'starting' || s.phase === 'stopping'
  const idle = s.phase === 'idle' || s.phase === 'error'
  const updating = !!s.updating

  $('lab').hidden = !s.lab
  $('status').dataset.p = updating ? 'starting' : s.phase
  $('status').textContent = updating ? (s.updateMessage || 'Atualizando OpenCode…') : s.message

  // Folder confirmation & details
  const notice = $('folder-notice')
  if (s.folderNotice) {
    notice.hidden = false
    notice.textContent = (s.folderNotice.startsWith('Pasta confirmada:') ? '✓ ' : '') + s.folderNotice
    notice.classList.toggle('is-user', s.folderNotice.startsWith('Pasta confirmada:'))
  } else {
    notice.hidden = true
  }

  const box = $('selected-box')
  box.classList.toggle('user-picked', !s.demo)
  $('folder-badge').textContent = s.demo ? 'Exemplo pronto' : '✓ Pasta do seu PC selecionada'
  $('folder').textContent = s.folder

  const fp = $('folder-path')
  if (s.folderPath) {
    fp.hidden = false
    fp.textContent = s.folderPath
    fp.title = s.folderPath
  } else {
    fp.hidden = true
    fp.textContent = ''
  }

  const isRo = s.mode === 'ro'
  const skipText = s.skipped
    ? ' · ' + s.skipped + (s.skipped === 1 ? ' item ignorado' : ' itens ignorados') +
      (Array.isArray(s.skippedNames) && s.skippedNames.length > 0 ? ' (' + s.skippedNames.join(', ') + (s.skipped > s.skippedNames.length ? ', …' : '') + ')' : '')
    : ''
  if (s.files === 0) {
    $('files').textContent = (isRo
      ? 'Pasta vazia (0 arquivos) · no modo somente leitura o OpenCode não cria nem edita arquivos'
      : 'Pasta vazia (0 arquivos) · pronta para criar arquivos na bolha') + skipText
  } else {
    $('files').textContent = s.files + (s.files === 1 ? ' arquivo' : ' arquivos') + ' · ' + formatBytes(s.bytes) + skipText
  }

  const prev = $('preview')
  if (Array.isArray(s.preview) && s.preview.length > 0) {
    const extra = s.files > s.preview.length ? ' · +' + (s.files - s.preview.length) : ''
    prev.hidden = false
    prev.textContent = s.preview.join(' · ') + extra
  } else {
    prev.hidden = true
    prev.textContent = ''
  }

  $('demo').hidden = s.demo || !idle || updating
  $('pick').hidden = !idle
  $('pick').disabled = updating
  $('pick').textContent = s.demo ? 'Escolher pasta do computador' : 'Trocar pasta do computador'
  $('stop').hidden = idle
  $('stop').disabled = s.phase === 'stopping'

  $('mode-free').classList.toggle('active', !isRo)
  $('mode-ro').classList.toggle('active', isRo)
  $('mode-free').disabled = !idle || updating
  $('mode-ro').disabled = !idle || updating
  $('modedesc').textContent = isRo
    ? 'Modo leitura: arquivos copiados em somente leitura; edição, terminal integrado, shell e Harness ficam bloqueados. Troca de modelos e provedores continua livre.'
    : 'O OpenCode pode editar arquivos e usar terminal livremente na cópia descartável. Seus originais nunca são tocados.'

  // OpenCode version & built-in updater
  $('oc-version').textContent = s.opencodeVersion
    ? 'OpenCode ' + s.opencodeVersion + ' (oficial completo)'
    : 'OpenCode oficial completo'
  const updBtn = $('update-oc')
  updBtn.disabled = !idle || updating
  updBtn.textContent = updating ? 'Atualizando…' : 'Atualizar OpenCode'
  updBtn.title = !idle ? 'Descarte a bolha atual para atualizar o OpenCode' : 'Verifica e atualiza para o OpenCode oficial mais recente e o catálogo completo de provedores'

  const updSt = $('update-status')
  if (s.updateError) {
    updSt.hidden = false
    updSt.className = 'update-status err'
    updSt.textContent = 'Erro ao atualizar: ' + s.updateError
  } else if (s.updateMessage) {
    updSt.hidden = false
    updSt.className = updating ? 'update-status busy' : 'update-status ok'
    updSt.textContent = s.updateMessage
  } else {
    updSt.hidden = true
  }

  $('start').hidden = ready
  $('start').disabled = starting || updating
  if (updating) {
    $('start').textContent = 'Aguarde a atualização do OpenCode…'
  } else if (starting) {
    $('start').textContent = s.message + '…'
  } else if (s.demo) {
    $('start').textContent = 'Iniciar bolha com exemplo e abrir OpenCode App'
  } else {
    $('start').textContent = 'Iniciar bolha com "' + s.folder + '" e abrir OpenCode App'
  }

  $('open-app').hidden = !ready
  $('open-harness').hidden = !ready || !s.harness

  if (ready) {
    $('launch-desc').textContent = isRo
      ? 'A bolha está ativa em modo somente leitura com "' + s.folder + '". O OpenCode App oficial já abre em janela dedicada — edição, terminal, shell e Harness ficam bloqueados neste modo.'
      : 'A bolha está ativa com "' + s.folder + '". O OpenCode App oficial já abre em janela dedicada — você pode reabri-lo ou abrir o Harness no terminal quando quiser.'
    $('launch-hint').textContent = 'Mantenha o OpenCode App, o Harness ou esta janela abertos enquanto estiver usando a bolha.'
  } else if (starting) {
    $('launch-desc').textContent = 'Subindo o Linux isolado em memória com a cópia filtrada de "' + s.folder + '". Assim que ficar pronto, o OpenCode App abre automaticamente.'
    $('launch-hint').textContent = 'Aguarde alguns segundos…'
  } else {
    $('launch-desc').textContent = 'Inicie a bolha para abrir o OpenCode App oficial completo (todos os provedores e plugins padrão) em janela dedicada, isolado do seu Windows.'
    $('launch-hint').textContent = 'A primeira abertura após instalar leva ~35–40 s (varredura inicial do Windows Defender). Depois fica em ~10–15 s.'
  }
}

async function action(path, data = {}) {
  if (closed || waiting) return
  const post = path !== 'state'
  if (post) { waiting = true; $('error').textContent = '' }
  if (path === 'pick') { $('status').textContent = 'Escolha a pasta na janela do Windows…'; $('pick').disabled = true }
  const seq = ++rev
  try {
    const opts = { method: post ? 'POST' : 'GET', headers: { 'Content-Type': 'application/json', 'X-Privacy-Box': '1' } }
    if (post) opts.body = JSON.stringify(data)
    const res = await fetch('/box/' + path, opts)
    if (seq !== rev || closed) return
    const s = await res.json()
    if (!res.ok) throw Error(s.error || 'Erro')
    if (path === 'quit') {
      closed = true
      document.querySelector('main').innerHTML = '<div class="bye"><h2>Bolha encerrada.</h2><p>Os arquivos temporários e a sessão foram descartados. Você já pode fechar esta janela.</p></div>'
      $('quit').hidden = true
      setTimeout(() => { try { window.close() } catch (_) {} }, 350)
      return
    }
    render(s)
  } catch (err) {
    $('error').textContent = post ? err.message : 'Sem conexão com a Privacy Box. Se a sessão terminou, abra o aplicativo novamente.'
  } finally {
    if (path === 'pick') $('pick').disabled = false
    if (post) waiting = false
  }
}

for (const k of ['pick', 'demo', 'start', 'stop', 'quit', 'open-app', 'open-harness']) {
  $(k).onclick = () => action(k)
}
$('update-oc').onclick = () => action('update')
$('mode-free').onclick = () => action('mode', { mode: 'free' })
$('mode-ro').onclick = () => action('mode', { mode: 'ro' })

action('state')
setInterval(() => action('state'), 1000)
