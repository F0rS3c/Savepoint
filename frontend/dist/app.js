(() => {
  const api = () => window.go && window.go.main && window.go.main.App;

  const state = {
    repoPath: '',
    repoName: '',
    view: 'status', // status | log | savepoints | file-history
    rightMode: 'diff', // diff | blame | file-content
    status: null,
    branches: [],
    identity: null,
    commits: [],
    logHasMore: false,
    logSearchAllMode: false,
    logFilterText: '',
    logFilterAuthor: '',
    fileHistory: { path: '', entries: [], selectedHash: '' },
    trackedFiles: [],
    trackedExpanded: false,
    trackedFilterText: '',
    selectedCommitFile: null, // { hash, shortHash, path, isMerge }
    review: { baselineKey: '', summary: null, selectedFile: null, revertSavepoints: {} },
    conflicts: { status: null, savepointId: '', retainedStash: '' },
    github: {
      connected: false,
      expired: false,
      deviceFlowConfigured: false,
      account: null,
      pollTimer: null,
      deviceCode: '',
      verificationUri: 'https://github.com/login/device',
      userCode: '',
    },
    remoteInfo: null,
    savepoints: [],
    selectedFile: null, // { path, group }
    selectedCommitHash: null,
    undoHistory: [], // { id, time, message, command, undoType, undoTarget, undoLabel, undone, restoredNote }
    amendInfo: null,
    savepointMeta: null,
    resetTargetHash: null,
    guardPendingFn: null,
    modalConfirmFn: null,
    modalAltFn: null,
  };

  function showBusy(title, stepText) {
    $('busy-title').textContent = title || 'Working…';
    $('busy-step-text').textContent = stepText || 'Please wait…';
    $('busy-overlay').classList.remove('hidden');
  }

  function updateBusyStep(stepText) {
    if (!$('busy-overlay').classList.contains('hidden')) {
      $('busy-step-text').textContent = stepText;
    }
  }

  function hideBusy() {
    $('busy-overlay').classList.add('hidden');
  }

  const $ = (id) => document.getElementById(id);

  // Command Preview Bar
  function setCommandPreview(cmd) {
    if (cmd) {
      $('command-preview-text').textContent = cmd;
    }
  }

  document.addEventListener('mouseover', (e) => {
    const el = e.target.closest('[data-cmd]');
    if (el && el.dataset.cmd) {
      setCommandPreview(el.dataset.cmd);
    }
  });

  function showToast(msg) {
    const el = $('status-toast');
    el.textContent = msg;
    setTimeout(() => {
      if (el.textContent === msg) el.textContent = '';
    }, 4000);
  }

  function showError(title, err) {
    $('error-title').textContent = title || 'Git Error';
    $('error-body').textContent = typeof err === 'string' ? err : (err?.message || String(err));
    $('error-overlay').classList.remove('hidden');
  }

  function showConfirm({ title, body, files = [], commands = [], confirmLabel = 'Confirm', danger = true, onConfirm, altLabel = '', onAlt = null, branchMoveWarning = '' }) {
    $('modal-title').textContent = title;
    $('modal-body').textContent = body;

    const warnEl = $('modal-branch-warning');
    if (branchMoveWarning) {
      warnEl.textContent = branchMoveWarning;
      warnEl.classList.remove('hidden');
    } else {
      warnEl.classList.add('hidden');
    }

    if (files.length > 0) {
      $('modal-files-list').innerHTML = files.map((f) => `<li>${escapeHtml(f)}</li>`).join('');
      $('modal-files-wrap').classList.remove('hidden');
    } else {
      $('modal-files-wrap').classList.add('hidden');
    }

    if (commands.length > 0) {
      $('modal-cmd-text').textContent = commands.join('\n');
      $('modal-cmd-wrap').classList.remove('hidden');
    } else {
      $('modal-cmd-wrap').classList.add('hidden');
    }

    const altBtn = $('modal-alt');
    if (altLabel && onAlt) {
      altBtn.textContent = altLabel;
      altBtn.classList.remove('hidden');
      state.modalAltFn = onAlt;
    } else {
      altBtn.classList.add('hidden');
      state.modalAltFn = null;
    }

    const btn = $('modal-confirm');
    btn.textContent = confirmLabel;
    btn.className = danger ? 'btn btn-danger' : 'btn btn-primary';
    state.modalConfirmFn = onConfirm;
    $('modal-overlay').classList.remove('hidden');
  }

  function closeConfirm() {
    $('modal-overlay').classList.add('hidden');
    state.modalConfirmFn = null;
    state.modalAltFn = null;
  }

  function recordAction(res) {
    if (!res) return;
    const entry = {
      id: Date.now() + Math.random(),
      time: new Date().toLocaleTimeString(),
      message: res.message || 'Action completed',
      command: res.command || (res.commands ? res.commands.join(' && ') : ''),
      undoType: res.undoType || '',
      undoTarget: res.undoTarget || '',
      undoLabel: res.undoLabel || '',
      undone: false,
      restoredNote: res.restoredNote || '',
    };
    state.undoHistory.unshift(entry);
    renderUndoTimeline();
    if (entry.command) setCommandPreview(entry.command);
    if (entry.message) showToast(entry.message);
  }

  function getUndoPreviewCommand(item) {
    switch (item.undoType) {
      case 'unstage':
        return `git restore --staged -- ${formatGitArg(item.undoTarget)}`;
      case 'stage':
        return `git add -- ${formatGitArg(item.undoTarget)}`;
      case 'unstage_all':
        return 'git restore --staged .';
      case 'unstage_hunk_patch':
        return 'git apply --cached --reverse -';
      case 'stage_hunk_patch':
        return 'git apply --cached -';
      case 'reset_soft':
        return 'git reset --soft HEAD~1';
      case 'reset_to_head':
        return `git reset --soft ${formatGitArg(item.undoTarget)}`;
      case 'recreate_branch': {
        const parts = String(item.undoTarget || '').split('\x1f');
        return parts.length === 2 ? `git branch ${formatGitArg(parts[0])} ${parts[1]}` : 'Preview: recreate branch';
      }
      case 'switch_branch':
        return `git switch ${formatGitArg(item.undoTarget)}`;
      case 'restore_savepoint':
        return `Preview: restore pre-action savepoint (${item.undoTarget})`;
      case 'restore_savepoint_and_ref': {
        const parts = String(item.undoTarget || '').split('\x1f');
        return parts.length === 3
          ? `git update-ref refs/heads/${parts[1]} ${parts[2]} (after savepoint restore)`
          : 'Preview: restore pre-restore state & branch ref';
      }
      case 'unstage_paths': {
        const paths = String(item.undoTarget || '').split('\x1f').filter(Boolean);
        return `git restore --staged -- ${paths.map(formatGitArg).join(' ')}`;
      }
      case 'restore_index_blob': {
        const parts = String(item.undoTarget || '').split('\x1f');
        return parts.length === 3 ? `git update-index --add --cacheinfo ${parts[0]},${parts[1]},${parts[2]}` : 'git update-index --add --cacheinfo ...';
      }
      case 'remove_origin':
        return 'git remote remove origin';
      default:
        return `Preview: ${item.undoLabel || 'undo'}`;
    }
  }

  function formatGitArg(arg) {
    if (!arg || /[\s"']/.test(arg)) {
      return `"${String(arg || '').replace(/"/g, '\\"')}"`;
    }
    return arg;
  }

  function renderUndoTimeline() {
    const list = $('undo-list');
    if (state.undoHistory.length === 0) {
      list.innerHTML = '<li class="empty-inline">No actions run in this session yet.</li>';
      return;
    }
    list.innerHTML = state.undoHistory.map((item, idx) => {
      const canUndo = Boolean(item.undoType) && !item.undone;
      const undoCmd = canUndo ? getUndoPreviewCommand(item) : '';
      let rightCell = '';
      if (canUndo) {
        rightCell = `<button class="btn btn-xs btn-secondary" data-undo-idx="${idx}" data-cmd="${escapeAttr(undoCmd)}">Undo</button>`;
      } else if (item.undone) {
        rightCell = '<span class="muted">undone</span>';
      } else {
        rightCell = '<span class="muted">not undoable</span>';
      }
      const noteHtml = item.restoredNote
        ? `<div class="muted">${escapeHtml(item.restoredNote)}</div>`
        : '';
      return `
        <li class="undo-item">
          <div class="undo-item-info">
            <div>${escapeHtml(item.message)} <span class="muted">(${escapeHtml(item.time)})</span></div>
            <div class="undo-cmd">${escapeHtml(item.command)}</div>
            ${noteHtml}
          </div>
          ${rightCell}
        </li>
      `;
    }).join('');

    list.querySelectorAll('[data-undo-idx]').forEach((btn) => {
      btn.addEventListener('click', () => runUndoByIndex(Number(btn.dataset.undoIdx)));
    });
  }

  function applyRestoredCommitMessage(res) {
    if (!res || !res.undoMessage) return;
    const msgBox = $('commit-message');
    if (msgBox.value.trim() === '') {
      msgBox.value = res.undoMessage;
      updateCommitButtonState();
    } else {
      res.restoredNote = `Original commit message available (commit box was not empty): "${res.undoMessage}"`;
    }
  }

  async function runUndoByIndex(idx) {
    const item = state.undoHistory[idx];
    if (!item || !item.undoType || item.undone || !state.repoPath) return;
    try {
      const res = await api().UndoAction(state.repoPath, item.undoType, item.undoTarget || '');
      item.undone = true;
      applyRestoredCommitMessage(res);
      recordAction(res);
      await refreshAll();
      if (state.view === 'log') {
        if (state.commits.length > 0) {
          await selectCommit(state.commits[0].hash);
        } else {
          state.selectedCommitHash = null;
          clearDiffViewer('No commits in this repository yet.');
        }
      } else if (state.view === 'review') {
        await refreshReview();
      } else if (state.view === 'conflicts') {
        await syncViewerAfterSwitch();
      } else {
        await syncSelectedDiff();
      }
    } catch (err) {
      showError('Undo Failed', err);
    }
  }

  // App Info & Git Check
  async function loadAppInfo() {
    try {
      const info = await api().GetAppInfo();
      state.appInfo = info;
      $('live-marker').textContent = info.isDev ? info.liveMarker : `Savepoint v${info.version}`;
      $('about-title').textContent = `Savepoint v${info.version}`;
    } catch (err) {
      // Fallback keeps default static marker
    }
  }

  async function checkGit() {
    try {
      const res = await api().CheckGit();
      if (!res.available) {
        $('git-missing-detail').textContent = res.error;
        $('git-missing-screen').classList.remove('hidden');
        $('app-shell').classList.add('hidden');
        return false;
      }
      $('git-missing-screen').classList.add('hidden');
      $('app-shell').classList.remove('hidden');
      return true;
    } catch (err) {
      showError('Startup Check Failed', err);
      return false;
    }
  }

  // Recent Repos
  async function loadRecents() {
    try {
      const recents = await api().GetRecentRepos();
      const ul = $('recent-list');
      if (!recents || recents.length === 0) {
        ul.innerHTML = '<li class="empty-inline">No recent repos</li>';
        return;
      }
      ul.innerHTML = recents.map((r) => `
        <li class="sidebar-item ${r.path === state.repoPath ? 'current' : ''}" data-recent-path="${escapeAttr(r.path)}" data-cmd="git status --porcelain=v2 --branch" title="${escapeAttr(r.path)}">
          <span class="sidebar-item-label">${escapeHtml(r.name)}</span>
          <button class="btn-icon" data-remove-recent="${escapeAttr(r.path)}" title="Remove from recents">×</button>
        </li>
      `).join('');

      ul.querySelectorAll('[data-recent-path]').forEach((li) => {
        li.addEventListener('click', (e) => {
          if (e.target.dataset.removeRecent) return;
          openRepoByPath(li.dataset.recentPath);
        });
      });
      ul.querySelectorAll('[data-remove-recent]').forEach((btn) => {
        btn.addEventListener('click', async (e) => {
          e.stopPropagation();
          await api().RemoveRecentRepo(btn.dataset.removeRecent);
          loadRecents();
        });
      });
    } catch (err) {
      showError('Recent Repositories Error', err);
    }
  }

  async function openRepoDialog() {
    try {
      const info = await api().OpenRepoDialog();
      if (!info) return;
      applyOpenedRepo(info);
    } catch (err) {
      showError('Could Not Open Repository', err);
    }
  }

  async function openRepoByPath(path) {
    try {
      const info = await api().OpenRepo(path);
      applyOpenedRepo(info);
    } catch (err) {
      showError('Could Not Open Repository', err);
    }
  }

  async function applyOpenedRepo(info) {
    state.repoPath = info.path;
    state.repoName = info.name;
    state.selectedFile = null;
    state.selectedCommitHash = null;
    $('repo-name').textContent = info.name;
    $('empty-repo-prompt').classList.add('hidden');
    $('status-groups').classList.remove('hidden');
    await loadRecents();
    await refreshAll();
  }

  async function refreshAll() {
    if (!state.repoPath) return;
    await refreshStatus();
    await Promise.all([
      refreshBranches(),
      refreshIdentity(),
      refreshAmendInfo(),
      refreshSavepoints(),
      refreshTrackedFiles(),
      refreshConflicts(),
      refreshRemoteInfo(),
      state.view === 'log' ? refreshLog() : Promise.resolve(),
      state.view === 'review' ? refreshReview() : Promise.resolve(),
    ]);
  }

  async function refreshStatus() {
    if (!state.repoPath) return;
    try {
      const st = await api().GetStatus(state.repoPath);
      state.status = st;
      renderStatus();
      updateCommitButtonState();
    } catch (err) {
      showError('Status Refresh Failed', err);
    }
  }

  function renderStatus() {
    const st = state.status;
    if (!st) return;

    $('repo-branch-pill').textContent = st.branch || 'HEAD';
    $('status-branch').textContent = `branch: ${st.branch || '—'}`;
    $('status-dirty').textContent = `dirty: ${st.dirtyCount}`;
    $('nav-dirty-badge').textContent = String(st.dirtyCount);

    const ab = $('repo-ab-pill');
    if (st.ahead > 0 || st.behind > 0) {
      ab.textContent = `↑${st.ahead} ↓${st.behind}`;
      ab.classList.remove('hidden');
    } else {
      ab.classList.add('hidden');
    }

    $('count-staged').textContent = String(st.staged.length);
    $('count-changed').textContent = String(st.changed.length);
    $('count-untracked').textContent = String(st.untracked.length);
    $('commit-staged-summary').textContent = `${st.staged.length} staged file(s)`;

    renderFileGroup('list-staged', st.staged, 'staged');
    renderFileGroup('list-changed', st.changed, 'changed');
    renderFileGroup('list-untracked', st.untracked, 'untracked');
  }

  function renderFileGroup(listId, files, group) {
    const ul = $(listId);
    if (!files || files.length === 0) {
      ul.innerHTML = '<li class="empty-inline" style="padding:6px 10px;">None</li>';
      return;
    }

    ul.innerHTML = files.map((f) => {
      const isSelected = state.selectedFile && state.selectedFile.path === f.path && state.selectedFile.group === group;
      const stClass = f.status === '?' ? 'st-Q' : `st-${f.status}`;
      const statsHtml = group === 'untracked'
        ? '<span class="muted">new</span>'
        : (f.isBinary
            ? '<span class="muted">bin</span>'
            : `<span class="stat-add">+${f.added}</span><span class="stat-del">-${f.deleted}</span>`);

      let actionsHtml = '';
      const isUntracked = group === 'untracked';
      const blameBtn = isUntracked
        ? `<button class="btn btn-xs btn-secondary" disabled title="Blame is not available for untracked files (no commits yet)" data-cmd="Preview: blame unavailable (untracked file)">Blame</button>`
        : `<button class="btn btn-xs btn-secondary" data-act="blame" data-path="${escapeAttr(f.path)}" data-cmd="${escapeAttr(`git blame --porcelain -- ${formatGitArg(f.path)}`)}">Blame</button>`;
      const histBtn = isUntracked
        ? `<button class="btn btn-xs btn-secondary" disabled title="History is not available for untracked files" data-cmd="Preview: history unavailable (untracked file)">History</button>`
        : `<button class="btn btn-xs btn-secondary" data-act="history" data-path="${escapeAttr(f.path)}" data-cmd="${escapeAttr(`git log --follow --numstat --pretty=format:__SP_FH__%H%x1f%h%x1f%s%x1f%an%x1f%ar%x1f%at -n 50 -- ${formatGitArg(f.path)}`)}">History</button>`;

      if (group === 'staged') {
        actionsHtml = `${blameBtn}${histBtn}<button class="btn btn-xs btn-secondary" data-act="unstage" data-path="${escapeAttr(f.path)}" data-cmd="${escapeAttr(`git restore --staged -- ${formatGitArg(f.path)}`)}">Unstage</button>`;
      } else {
        const discardCmd = isUntracked
          ? `Preview: delete untracked file ${f.path} (after savepoint)`
          : `git restore -- ${formatGitArg(f.path)}`;
        actionsHtml = `
          ${blameBtn}
          ${histBtn}
          <button class="btn btn-xs btn-secondary" data-act="stage" data-path="${escapeAttr(f.path)}" data-cmd="${escapeAttr(`git add -- ${formatGitArg(f.path)}`)}">Stage</button>
          <button class="btn btn-xs btn-danger" data-act="discard" data-path="${escapeAttr(f.path)}" data-untracked="${isUntracked}" data-cmd="${escapeAttr(discardCmd)}">Discard</button>
        `;
      }

      const rowCmd = group === 'staged'
        ? `git diff --cached -- ${formatGitArg(f.path)}`
        : (group === 'changed'
            ? `git diff -- ${formatGitArg(f.path)}`
            : `Preview: read untracked file ${f.path} (no git diff run)`);

      return `
        <li class="file-row ${isSelected ? 'selected' : ''}" data-select-path="${escapeAttr(f.path)}" data-select-group="${group}" data-cmd="${escapeAttr(rowCmd)}">
          <span class="status-icon ${stClass}">${escapeHtml(f.status)}</span>
          <span class="file-path" title="${escapeAttr(f.path)}">${escapeHtml(f.path)}</span>
          <span class="file-stats">${statsHtml}</span>
          <span class="file-actions">${actionsHtml}</span>
        </li>
      `;
    }).join('');

    ul.querySelectorAll('.file-row').forEach((row) => {
      row.addEventListener('click', (e) => {
        if (e.target.closest('button')) return;
        selectFile(row.dataset.selectPath, row.dataset.selectGroup);
      });
    });

    ul.querySelectorAll('[data-act]').forEach((btn) => {
      btn.addEventListener('click', async (e) => {
        e.stopPropagation();
        const act = btn.dataset.act;
        const path = btn.dataset.path;
        if (act === 'stage') await doStageFile(path);
        else if (act === 'unstage') await doUnstageFile(path);
        else if (act === 'discard') confirmDiscardFile(path, btn.dataset.untracked === 'true');
        else if (act === 'blame') {
          state.selectedFile = { path, group };
          renderStatus();
          await openBlameForFile(path);
        } else if (act === 'history') {
          await openFileHistory(path);
        }
      });
    });
  }

  function updateRightPaneToolbar() {
    const showStatusControls = state.view === 'status' && Boolean(state.selectedFile);
    const showCommitFileControls = state.view === 'log' && Boolean(state.selectedCommitFile);
    const showControls = showStatusControls || showCommitFileControls;

    const diffBtn = $('btn-view-diff');
    const blameBtn = $('btn-view-blame');
    const histBtn = $('btn-view-file-history');
    const viewAtBtn = $('btn-view-file-at-commit');

    diffBtn.classList.toggle('hidden', !showControls);
    blameBtn.classList.toggle('hidden', !showControls);
    histBtn.classList.toggle('hidden', !showControls);
    viewAtBtn.classList.toggle('hidden', !showCommitFileControls);

    if (showStatusControls) {
      const { path, group } = state.selectedFile;
      const isUntracked = group === 'untracked';
      blameBtn.disabled = isUntracked;
      histBtn.disabled = isUntracked;
      blameBtn.title = isUntracked ? 'Blame is not available for untracked files (no commits yet)' : 'View git blame';
      histBtn.title = isUntracked ? 'History is not available for untracked files' : 'View file commit history';
      blameBtn.dataset.cmd = isUntracked ? 'Preview: blame unavailable (untracked file)' : `git blame --porcelain -- ${formatGitArg(path)}`;
      histBtn.dataset.cmd = isUntracked ? 'Preview: history unavailable (untracked file)' : `git log --follow --numstat -n 50 -- ${formatGitArg(path)}`;
      diffBtn.dataset.cmd = group === 'staged' ? `git diff --cached -- ${formatGitArg(path)}` : `git diff -- ${formatGitArg(path)}`;
    } else if (showCommitFileControls) {
      const { hash, path, isMerge } = state.selectedCommitFile;
      blameBtn.disabled = false;
      histBtn.disabled = false;
      blameBtn.title = `View git blame at ${hash.slice(0, 7)}`;
      histBtn.title = 'View file commit history';
      diffBtn.dataset.cmd = isMerge
        ? `git diff ${hash}^1 ${hash} -- ${formatGitArg(path)}`
        : `git show --pretty=format: ${hash} -- ${formatGitArg(path)}`;
      blameBtn.dataset.cmd = `git blame --porcelain ${hash} -- ${formatGitArg(path)}`;
      histBtn.dataset.cmd = `git log --follow --numstat -n 50 -- ${formatGitArg(path)}`;
      viewAtBtn.dataset.cmd = `git show ${hash}:${path}`;
    }
  }

  function clearDiffViewer(message = 'Select a file or commit to view its diff.') {
    state.rightMode = 'diff';
    $('diff-title').textContent = 'Diff Viewer';
    $('diff-content').innerHTML = `<div class="empty-state">${escapeHtml(message)}</div>`;
    updateRightPaneToolbar();
  }

  async function syncSelectedDiff(preferredGroup = null) {
    if (state.view !== 'status') return;
    if (!state.selectedFile || !state.status) {
      clearDiffViewer('Select a file to view its diff.');
      return;
    }
    const { path, group } = state.selectedFile;
    if (preferredGroup && (state.status[preferredGroup] || []).some((f) => f.path === path)) {
      await selectFile(path, preferredGroup);
      return;
    }
    const list = state.status[group] || [];
    if (list.some((f) => f.path === path)) {
      await selectFile(path, group);
      return;
    }
    const fallbackOrder = group === 'staged'
      ? ['changed', 'untracked']
      : ['staged', 'changed', 'untracked'].filter((g) => g !== group);
    for (const nextGroup of fallbackOrder) {
      if ((state.status[nextGroup] || []).some((f) => f.path === path)) {
        await selectFile(path, nextGroup);
        return;
      }
    }
    state.selectedFile = null;
    renderStatus();
    clearDiffViewer('Select a file to view its diff.');
  }

  async function selectFile(path, group) {
    state.selectedFile = { path, group };
    state.selectedCommitFile = null;
    state.rightMode = 'diff';
    renderStatus();
    updateRightPaneToolbar();
    $('right-pane').classList.remove('collapsed');
    $('diff-title').textContent = `${path} (${group})`;
    const expectedCmd = group === 'staged'
      ? `git diff --cached -- ${formatGitArg(path)}`
      : (group === 'changed'
          ? `git diff -- ${formatGitArg(path)}`
          : `Preview: read untracked file ${path} (no git diff run)`);
    try {
      const diff = await api().GetFileDiff(state.repoPath, path, group === 'staged', group === 'untracked');
      setCommandPreview(expectedCmd);
      renderDiffFiles([diff], group);
    } catch (err) {
      showError('Diff Error', err);
    }
  }

  async function openBlameForFile(path, commitHash = '') {
    state.rightMode = 'blame';
    updateRightPaneToolbar();
    $('right-pane').classList.remove('collapsed');
    $('diff-title').textContent = commitHash
      ? `${path} @ ${commitHash.slice(0, 7)} (blame)`
      : `${path} (blame)`;
    $('diff-content').innerHTML = '<div class="empty-state">Loading git blame…</div>';
    try {
      const blame = await api().GetBlame(state.repoPath, path, commitHash);
      if (blame.command) setCommandPreview(blame.command);
      renderBlame(blame);
    } catch (err) {
      showError('Blame Failed', err);
    }
  }

  async function refreshTrackedFiles() {
    if (!state.repoPath) return;
    try {
      const res = await api().ListTrackedFiles(state.repoPath);
      state.trackedFiles = res.files || [];
      $('count-tracked').textContent = String(state.trackedFiles.length);
      if (state.trackedExpanded) {
        renderTrackedFiles();
      }
    } catch (err) {
      state.trackedFiles = [];
    }
  }

  function renderTrackedFiles() {
    const ul = $('list-tracked-files');
    const q = state.trackedFilterText.trim().toLowerCase();
    const list = q
      ? state.trackedFiles.filter((p) => p.toLowerCase().includes(q))
      : state.trackedFiles;
    if (list.length === 0) {
      ul.innerHTML = '<li class="empty-inline" style="padding:6px 10px;">No matching tracked files</li>';
      return;
    }

    const statusMap = new Map();
    if (state.status) {
      for (const f of (state.status.staged || [])) statusMap.set(f.path, f.status);
      for (const f of (state.status.changed || [])) {
        if (!statusMap.has(f.path)) statusMap.set(f.path, f.status);
      }
    }

    ul.innerHTML = list.map((p) => {
      const st = statusMap.get(p) || '';
      const iconHtml = st ? `<span class="status-icon st-${escapeAttr(st)}">${escapeHtml(st)}</span>` : '<span class="status-icon"></span>';
      return `
        <li class="file-row" data-tracked-path="${escapeAttr(p)}" data-cmd="git ls-files">
          ${iconHtml}
          <span class="file-path" title="${escapeAttr(p)}">${escapeHtml(p)}</span>
          <span class="file-actions">
            <button class="btn btn-xs btn-secondary" data-tracked-act="blame" data-path="${escapeAttr(p)}" data-cmd="${escapeAttr(`git blame --porcelain -- ${formatGitArg(p)}`)}">Blame</button>
            <button class="btn btn-xs btn-secondary" data-tracked-act="history" data-path="${escapeAttr(p)}" data-cmd="${escapeAttr(`git log --follow --numstat -n 50 -- ${formatGitArg(p)}`)}">History</button>
          </span>
        </li>
      `;
    }).join('');

    ul.querySelectorAll('[data-tracked-act]').forEach((btn) => {
      btn.addEventListener('click', async (e) => {
        e.stopPropagation();
        const p = btn.dataset.path;
        if (btn.dataset.trackedAct === 'blame') {
          state.selectedFile = { path: p, group: 'changed' };
          await openBlameForFile(p, '');
        } else {
          await openFileHistory(p);
        }
      });
    });
  }

  function renderBlame(blame) {
    const container = $('diff-content');
    if (blame.isBinary) {
      container.innerHTML = '<div class="empty-state">Blame is not available for binary files.</div>';
      return;
    }
    if (!blame.lines || blame.lines.length === 0) {
      container.innerHTML = '<div class="empty-state">No blame lines available.</div>';
      return;
    }

    const banner = blame.truncated
      ? `<div class="blame-note-banner">Showing first 5,000 lines (of ${blame.totalLines} total lines).</div>`
      : '';

    let rowsHtml = '';
    let prevHash = null;
    for (const ln of blame.lines) {
      if (ln.hash !== prevHash) {
        prevHash = ln.hash;
        if (ln.isUncommitted) {
          rowsHtml += `
            <tr class="blame-group-header blame-uncommitted">
              <td colspan="3"><strong>Not committed yet</strong> — working tree changes</td>
            </tr>
          `;
        } else {
          rowsHtml += `
            <tr class="blame-group-header">
              <td colspan="3">
                <span class="blame-hash-link" data-jump-commit="${escapeAttr(ln.hash)}" data-cmd="${escapeAttr(`git show --pretty=format: ${ln.hash}`)}">${escapeHtml(ln.shortHash)}</span>
                <strong>${escapeHtml(ln.author)}</strong>
                <span class="muted">· ${escapeHtml(ln.relativeTime)} · ${escapeHtml(ln.summary)}</span>
              </td>
            </tr>
          `;
        }
      }
      const lineCls = ln.isUncommitted ? 'blame-uncommitted-line' : '';
      const metaText = ln.isUncommitted ? 'Not committed yet' : `${ln.shortHash} ${ln.author}`;
      rowsHtml += `
        <tr class="blame-line-row ${lineCls}">
          <td class="diff-ln">${ln.finalLine}</td>
          <td class="blame-meta-cell" title="${escapeAttr(metaText)}">${ln.isUncommitted ? 'Not committed yet' : `<span class="blame-hash-link" data-jump-commit="${escapeAttr(ln.hash)}">${escapeHtml(ln.shortHash)}</span>${escapeHtml(ln.author)}`}</td>
          <td>${escapeHtml(ln.content)}</td>
        </tr>
      `;
    }

    container.innerHTML = `${banner}<div class="diff-lines-scroll"><table class="blame-table"><tbody>${rowsHtml}</tbody></table></div>`;
    container.querySelectorAll('[data-jump-commit]').forEach((el) => {
      el.addEventListener('click', () => jumpToCommitInLog(el.dataset.jumpCommit));
    });
  }

  async function jumpToCommitInLog(hash) {
    await switchView('log', hash);
  }

  function renderDiffFiles(diffFiles, group) {
    const container = $('diff-content');
    if (!diffFiles || diffFiles.length === 0) {
      container.innerHTML = '<div class="empty-state">No diff available.</div>';
      return;
    }

    container.innerHTML = diffFiles.map((df) => {
      if (df.isBinary) {
        return `<div class="diff-file-block"><div class="diff-file-header">${escapeHtml(df.newPath || df.oldPath)}</div><div class="empty-state">Binary file</div></div>`;
      }
      if (!df.hunks || df.hunks.length === 0) {
        return `<div class="diff-file-block"><div class="diff-file-header">${escapeHtml(df.newPath || df.oldPath)}</div><div class="empty-state">No textual changes</div></div>`;
      }

      const hunksHtml = df.hunks.map((h) => {
        let hunkBtn = '';
        if (group === 'changed') {
          hunkBtn = `<button class="btn btn-xs btn-secondary" data-hunk-act="stage" data-hunk-idx="${h.index}" data-path="${escapeAttr(df.newPath || df.oldPath)}" data-cmd="git apply --cached -">Stage Hunk</button>`;
        } else if (group === 'staged') {
          hunkBtn = `<button class="btn btn-xs btn-secondary" data-hunk-act="unstage" data-hunk-idx="${h.index}" data-path="${escapeAttr(df.newPath || df.oldPath)}" data-cmd="git apply --cached --reverse -">Unstage Hunk</button>`;
        } else if (group === 'review') {
          const rPath = df.newPath || df.oldPath;
          if (h.kept) {
            hunkBtn = `
              <span class="file-actions">
                <span class="hunk-kept-badge">Kept ✓ staged</span>
                <button class="btn btn-xs btn-secondary" data-review-hunk="unkeep" data-hunk-idx="${h.index}" data-path="${escapeAttr(rPath)}" data-cmd="${escapeAttr(`git restore --staged -- ${formatGitArg(rPath)}`)}">Unkeep</button>
              </span>
            `;
          } else {
            hunkBtn = `
              <span class="file-actions">
                <button class="btn btn-xs btn-primary" data-review-hunk="keep" data-hunk-idx="${h.index}" data-path="${escapeAttr(rPath)}" data-cmd="git hash-object -w --stdin && git update-index --add --cacheinfo ...">Keep</button>
                <button class="btn btn-xs btn-danger" data-review-hunk="revert" data-hunk-idx="${h.index}" data-path="${escapeAttr(rPath)}" data-cmd="git apply --reverse -">Revert hunk</button>
              </span>
            `;
          }
        }

        const rowsHtml = h.lines.map((ln) => {
          const cls = ln.type === 'add' ? 'diff-add' : (ln.type === 'del' ? 'diff-del' : (ln.type === 'meta' ? 'diff-meta' : ''));
          const sign = ln.type === 'add' ? '+' : (ln.type === 'del' ? '-' : ' ');
          const oldLn = ln.oldLine > 0 ? ln.oldLine : '';
          const newLn = ln.newLine > 0 ? ln.newLine : '';
          return `<tr class="diff-line-row ${cls}"><td class="diff-ln">${oldLn}</td><td class="diff-ln">${newLn}</td><td class="diff-sign">${sign}</td><td>${escapeHtml(ln.content)}</td></tr>`;
        }).join('');

        return `
          <div class="diff-hunk ${h.kept ? 'hunk-kept' : ''}">
            <div class="diff-hunk-header">
              <span>${escapeHtml(h.header)}</span>
              ${hunkBtn}
            </div>
            <div class="diff-lines-scroll">
              <table class="diff-table"><tbody>${rowsHtml}</tbody></table>
            </div>
          </div>
        `;
      }).join('');

      return `
        <div class="diff-file-block">
          <div class="diff-file-header">${escapeHtml(df.newPath || df.oldPath)}</div>
          ${hunksHtml}
        </div>
      `;
    }).join('');

    container.querySelectorAll('[data-hunk-act]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        const idx = Number(btn.dataset.hunkIdx);
        const path = btn.dataset.path;
        const isStage = btn.dataset.hunkAct === 'stage';
        try {
          const res = isStage
            ? await api().StageHunk(state.repoPath, path, idx)
            : await api().UnstageHunk(state.repoPath, path, idx);
          recordAction(res);
          await refreshAll();
          // Follow the just-unstaged hunk to changed diff when unstaging.
          await syncSelectedDiff(isStage ? null : 'changed');
        } catch (err) {
          showError('Hunk Operation Failed', err);
        }
      });
    });

    container.querySelectorAll('[data-review-hunk]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        const act = btn.dataset.reviewHunk;
        const idx = Number(btn.dataset.hunkIdx);
        const rPath = btn.dataset.path;
        if (act === 'keep') {
          await keepReviewHunkWithCheck(rPath, idx);
        } else if (act === 'unkeep') {
          try {
            const res = await api().UnkeepReviewHunk(state.repoPath, state.review.baselineKey, rPath, idx);
            recordAction(res);
            await refreshAll();
          } catch (err) {
            showError('Unkeep Hunk Failed', err);
          }
        } else {
          confirmRevertReviewHunk(rPath, idx);
        }
      });
    });
  }

  // Stage / Unstage / Discard
  async function doStageFile(path) {
    try {
      const res = await api().StageFile(state.repoPath, path);
      recordAction(res);
      await refreshAll();
      await syncSelectedDiff();
    } catch (err) {
      showError('Stage Failed', err);
    }
  }

  async function doUnstageFile(path) {
    try {
      const res = await api().UnstageFile(state.repoPath, path);
      recordAction(res);
      await refreshAll();
      await syncSelectedDiff();
    } catch (err) {
      showError('Unstage Failed', err);
    }
  }

  function confirmDiscardFile(path, untracked) {
    const cmd = untracked ? `rm ${path}` : `git restore -- ${path}`;
    showConfirm({
      title: 'Discard File Changes?',
      body: `This will discard uncommitted changes to "${path}". Savepoint will automatically create a safety savepoint first so you can recover if needed.`,
      files: [path],
      commands: ['git stash create (+ savepoint snapshot)', cmd],
      confirmLabel: 'Create Savepoint & Discard',
      danger: true,
      onConfirm: async () => {
        try {
          const res = await api().DiscardFile(state.repoPath, path, untracked);
          recordAction(res);
          await refreshAll();
          await syncSelectedDiff();
        } catch (err) {
          showError('Discard Failed', err);
        }
      },
    });
  }

  // Identity Guard & Commit
  async function refreshIdentity() {
    if (!state.repoPath) return;
    try {
      const id = await api().GetIdentity(state.repoPath);
      state.identity = id;
      const namePart = id.name || '(no user.name)';
      const emailPart = id.email || '(no user.email)';
      $('identity-display').textContent = `Author: ${namePart} <${emailPart}>`;

      if (!id.isNoreply) {
        $('identity-warning').textContent = id.warning || 'This commit will publish your real email';
        $('identity-warning').classList.remove('hidden');
        $('btn-fix-identity').classList.remove('hidden');
      } else {
        $('identity-warning').classList.add('hidden');
        $('btn-fix-identity').classList.add('hidden');
      }
    } catch (err) {
      showError('Identity Check Failed', err);
    }
  }

  function openIdentityDialog() {
    const id = state.identity || {};
    $('input-gh-user').value = id.suggestedUsername || '';
    $('input-gh-id').value = '';
    updateIdentityCmdPreview();
    $('identity-modal-overlay').classList.remove('hidden');
  }

  function updateIdentityCmdPreview() {
    const user = $('input-gh-user').value.trim() || '<username>';
    const ghId = $('input-gh-id').value.trim();
    const email = ghId ? `${ghId}+${user}@users.noreply.github.com` : `${user}@users.noreply.github.com`;
    $('identity-cmd-preview').textContent = `git config user.email "${email}"`;
  }

  async function refreshAmendInfo() {
    if (!state.repoPath) return;
    try {
      state.amendInfo = await api().GetAmendInfo(state.repoPath);
      updateCommitButtonState();
    } catch (err) {
      state.amendInfo = null;
    }
  }

  function updateCommitButtonState() {
    const stagedCount = state.status ? state.status.staged.length : 0;
    const hasConflicts = Boolean(
      (state.conflicts?.status?.hasConflicts) ||
      (state.status && (state.status.changed || []).some((f) => f.status === 'U'))
    );
    const msg = $('commit-message').value.trim();
    const btn = $('btn-commit');
    const amendBtn = $('btn-amend');
    const amendWarn = $('amend-pushed-warning');
    const reason = $('commit-disabled-reason');

    if (!state.repoPath) {
      btn.disabled = true;
      reason.textContent = 'Open a repository first';
      btn.dataset.cmd = 'Preview: open a repository first';
    } else if (hasConflicts) {
      btn.disabled = true;
      reason.textContent = 'Resolve all conflicts before committing';
      btn.dataset.cmd = 'Preview: resolve all unmerged conflicts before committing';
    } else if (stagedCount === 0) {
      btn.disabled = true;
      reason.textContent = 'Nothing staged to commit';
      btn.dataset.cmd = 'Preview: stage at least one file to commit';
    } else if (!msg) {
      btn.disabled = true;
      reason.textContent = 'Enter a commit message';
      btn.dataset.cmd = 'Preview: enter a commit message to run git commit -m';
    } else {
      btn.disabled = false;
      reason.textContent = 'Ready to commit';
      btn.dataset.cmd = `git commit -m ${formatGitArg(msg)}`;
    }

    const canAmend = Boolean(!hasConflicts && state.repoPath && state.amendInfo && state.amendInfo.hasHead && (msg.length > 0 || stagedCount > 0));
    if (canAmend) {
      amendBtn.classList.remove('hidden');
      amendBtn.dataset.cmd = msg
        ? `git commit --amend -m ${formatGitArg(msg)}`
        : 'git commit --amend --no-edit';
      if (state.amendInfo.pushedWarning) {
        amendWarn.textContent = state.amendInfo.pushedWarning;
        amendWarn.classList.remove('hidden');
      } else {
        amendWarn.classList.add('hidden');
      }
    } else {
      amendBtn.classList.add('hidden');
      amendWarn.classList.add('hidden');
    }
  }

  async function runWithGuard(actionLabel, executeFn) {
    try {
      const scan = await api().ScanStaged(state.repoPath);
      if (scan.clean) {
        await executeFn('guard: clean');
        return;
      }
      openGuardModal(scan, actionLabel, executeFn);
    } catch (err) {
      showError('Pre-Commit Guard Failed', err);
    }
  }

  function openGuardModal(scan, actionLabel, executeFn) {
    state.guardPendingFn = async () => {
      const note = `guard: overridden (${scan.blockerCount} blocker(s), ${scan.warningCount} warning(s))`;
      await executeFn(note);
    };

    $('guard-modal-title').textContent = `Pre-${actionLabel} Safety Guard`;
    $('guard-modal-summary').textContent = `${scan.blockerCount} blocker(s) and ${scan.warningCount} warning(s) found in staged changes.`;

    const ul = $('guard-findings-list');
    ul.innerHTML = (scan.findings || []).map((f) => {
      const cls = f.severity === 'blocker' ? 'guard-blocker' : 'guard-warning';
      const loc = f.line > 0 ? `${f.file}:${f.line}` : f.file;
      const excerpt = f.excerpt ? ` · excerpt: <code>${escapeHtml(f.excerpt)}</code>` : '';
      return `
        <li class="guard-finding ${cls}">
          <div>
            <div><span class="guard-badge">${escapeHtml(f.severity)}</span><strong>${escapeHtml(f.rule)}</strong></div>
            <div class="muted">${escapeHtml(loc)}${excerpt}</div>
            <div>${escapeHtml(f.detail)}</div>
          </div>
          <button class="btn btn-xs btn-secondary" data-guard-unstage="${escapeAttr(f.file)}" data-cmd="${escapeAttr(`git restore --staged -- ${formatGitArg(f.file)}`)}">Unstage file</button>
        </li>
      `;
    }).join('');

    ul.querySelectorAll('[data-guard-unstage]').forEach((btn) => {
      btn.addEventListener('click', async () => {
        try {
          const res = await api().UnstageFile(state.repoPath, btn.dataset.guardUnstage);
          recordAction(res);
          await refreshStatus();
          const reScan = await api().ScanStaged(state.repoPath);
          if (reScan.clean) {
            $('guard-modal-overlay').classList.add('hidden');
            state.guardPendingFn = null;
            showToast('All guard findings cleared.');
          } else {
            openGuardModal(reScan, actionLabel, executeFn);
          }
        } catch (err) {
          showError('Unstage Failed', err);
        }
      });
    });

    const checkWrap = $('guard-override-label');
    const checkbox = $('guard-override-checkbox');
    const proceedBtn = $('guard-proceed');
    checkbox.checked = false;
    if (scan.hasBlockers) {
      checkWrap.classList.remove('hidden');
      proceedBtn.disabled = true;
    } else {
      checkWrap.classList.add('hidden');
      proceedBtn.disabled = false;
    }

    $('guard-modal-overlay').classList.remove('hidden');
  }

  async function doCommit() {
    const msg = $('commit-message').value.trim();
    if (!msg || !state.repoPath) return;
    await runWithGuard('Commit', async (guardNote) => {
      try {
        const res = await api().Commit(state.repoPath, msg);
        res.message = `${res.message} (${guardNote})`;
        $('commit-message').value = '';
        recordAction(res);
        await refreshAll();
      } catch (err) {
        showError('Commit Failed', err);
      }
    });
  }

  async function doAmend() {
    if (!state.repoPath) return;
    const msg = $('commit-message').value.trim();
    await runWithGuard('Amend', async (guardNote) => {
      try {
        const res = await api().AmendCommit(state.repoPath, msg, guardNote);
        $('commit-message').value = '';
        recordAction(res);
        await refreshAll();
        await syncSelectedDiff();
      } catch (err) {
        showError('Amend Failed', err);
      }
    });
  }

  // Branches
  async function refreshBranches() {
    if (!state.repoPath) return;
    const ul = $('branch-list');
    try {
      const branches = await api().GetBranches(state.repoPath);
      state.branches = branches || [];
      if (state.branches.length === 0) {
        ul.innerHTML = '<li class="empty-inline">No local branches found.</li>';
        return;
      }
      ul.innerHTML = state.branches.map((b) => {
        const isCur = b.isCurrent || (state.status && !state.status.detached && state.status.branch === b.name);
        let upstreamMeta = '';
        if (b.upstream) {
          const trackPart = b.track ? ` [${b.track}]` : '';
          upstreamMeta = ` <span class="branch-upstream-meta">→ ${escapeHtml(b.upstream)}${escapeHtml(trackPart)}</span>`;
        } else if (b.track) {
          upstreamMeta = ` <span class="branch-upstream-meta">[${escapeHtml(b.track)}]</span>`;
        }
        const cmdAttr = isCur
          ? `Preview: current branch (${b.name})`
          : `git switch ${formatGitArg(b.name)}`;
        const delBtn = isCur
          ? ''
          : `<button class="btn-icon" data-del-branch="${escapeAttr(b.name)}" title="Delete branch ${escapeAttr(b.name)}" data-cmd="${escapeAttr(`git branch -d ${formatGitArg(b.name)}`)}">×</button>`;
        return `
          <li class="sidebar-item ${isCur ? 'current' : ''}" data-branch="${escapeAttr(b.name)}" data-cmd="${escapeAttr(cmdAttr)}">
            <span class="sidebar-item-label">${isCur ? '● ' : ''}${escapeHtml(b.name)}${upstreamMeta}</span>
            <span class="branch-actions">
              <span class="muted">${escapeHtml(b.hash)}</span>
              ${delBtn}
            </span>
          </li>
        `;
      }).join('');

      ul.querySelectorAll('[data-branch]').forEach((li) => {
        li.addEventListener('click', (e) => {
          if (e.target.closest('[data-del-branch]')) return;
          const name = li.dataset.branch;
          const cur = state.branches.find((b) => b.isCurrent);
          if ((cur && cur.name === name) || (state.status && !state.status.detached && state.status.branch === name)) return;
          requestSwitchBranch(name, cur ? cur.name : (state.status?.branch || 'HEAD'));
        });
      });

      ul.querySelectorAll('[data-del-branch]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          requestDeleteBranch(btn.dataset.delBranch);
        });
      });
    } catch (err) {
      state.branches = [];
      const msg = typeof err === 'string' ? err : (err?.message || String(err));
      ul.innerHTML = `<li class="empty-inline" title="${escapeAttr(msg)}">Could not load branches: ${escapeHtml(msg)}</li>`;
    }
  }

  function getDirtyBreakdown() {
    if (!state.status) return { tracked: 0, untracked: 0, total: 0 };
    const trackedPaths = new Set([
      ...(state.status.staged || []).map((f) => f.path),
      ...(state.status.changed || []).map((f) => f.path),
    ]);
    const tracked = trackedPaths.size;
    const untracked = (state.status.untracked || []).length;
    return { tracked, untracked, total: tracked + untracked };
  }

  function requestSwitchBranch(targetBranch, fromBranch) {
    const dirty = getDirtyBreakdown();
    if (dirty.total <= 0) {
      doSwitchBranch(targetBranch);
      return;
    }
    const spName = `pre-switch/${fromBranch}`;
    const switchCmd = `git switch ${formatGitArg(targetBranch)}`;
    const stashPushCmd = `git stash push --include-untracked -m ${formatGitArg(spName)}`;
    const applyCmd = 'git stash apply --index stash@{0}';
    showConfirm({
      title: `Switch to "${targetBranch}" with uncommitted changes?`,
      body: `You have ${dirty.tracked} tracked change(s), ${dirty.untracked} untracked file(s). "Create savepoint & switch" snapshots your state, stashes changes, switches, and reapplies them with --index.`,
      commands: [
        `Create savepoint & switch: git stash create && ${stashPushCmd} && ${switchCmd} && ${applyCmd}`,
        `Switch anyway: ${switchCmd}`,
      ],
      confirmLabel: 'Create savepoint & switch',
      danger: false,
      altLabel: 'Switch anyway',
      onAlt: () => doSwitchBranch(targetBranch),
      onConfirm: () => doSavepointAndSwitchBranch(targetBranch),
    });
  }

  async function syncViewerAfterSwitch() {
    const cfFiles = state.conflicts.status?.files || [];
    if (cfFiles.length > 0) {
      const keepExisting = state.conflicts.selectedFile && cfFiles.some((f) => f.path === state.conflicts.selectedFile);
      state.conflicts.selectedFile = keepExisting ? state.conflicts.selectedFile : cfFiles[0].path;
      await switchView('conflicts');
      await syncConflictDiffViewer();
      return;
    }
    state.conflicts.selectedFile = '';
    if (state.view === 'conflicts') {
      await switchView('status');
    } else {
      await syncSelectedDiff();
    }
  }

  async function doSavepointAndSwitchBranch(targetBranch) {
    showBusy('Saving & Switching Branch', 'Creating savepoint…');
    try {
      const res = await api().SavepointAndSwitchBranch(state.repoPath, targetBranch);
      recordAction(res);
      await refreshAll();
      if (res.hasConflicts) {
        state.conflicts.retainedStash = 'stash@{0}';
        state.conflicts.savepointId = '';
        await syncViewerAfterSwitch();
        showError('Switched with Reapply Conflicts', res.message);
      } else if (res.reapplyFailed) {
        state.conflicts.retainedStash = 'stash@{0}';
        await syncViewerAfterSwitch();
        const sp = res.savepoint;
        showConfirm({
          title: 'Reapply Failed After Branch Switch',
          body: res.message,
          commands: sp ? [`Restore savepoint ${sp.label}`] : [],
          confirmLabel: 'Restore pre-switch savepoint',
          danger: true,
          onConfirm: async () => {
            if (!sp) return;
            showBusy('Restoring Pre-Switch Savepoint', 'Restoring your pre-switch state…');
            try {
              const rRes = await api().RestoreSavepoint(state.repoPath, sp.id);
              recordAction(rRes);
              await refreshAll();
              await syncViewerAfterSwitch();
            } catch (rErr) {
              showError('Restore Savepoint Failed', rErr);
            } finally {
              hideBusy();
            }
          },
        });
      } else {
        await syncViewerAfterSwitch();
      }
    } catch (err) {
      showError('Savepoint & Switch Failed', err);
      await refreshAll();
      await syncViewerAfterSwitch();
    } finally {
      hideBusy();
    }
  }

  async function doSwitchBranch(name) {
    try {
      const res = await api().SwitchBranch(state.repoPath, name);
      recordAction(res);
      await refreshAll();
      await syncViewerAfterSwitch();
    } catch (err) {
      const msg = typeof err === 'string' ? err : (err?.message || String(err));
      if (msg.startsWith('DIRTY_SWITCH_BLOCKED:')) {
        const gitDetail = msg.slice('DIRTY_SWITCH_BLOCKED:'.length);
        showConfirm({
          title: `Git refused switch to "${name}"`,
          body: `Your local changes would be overwritten by checkout.\n\nGit details: ${gitDetail}`,
          commands: [
            `git stash push --include-untracked -m "pre-switch/${state.status?.branch || 'HEAD'}"`,
            `git switch ${formatGitArg(name)}`,
            'git stash apply --index stash@{0}',
          ],
          confirmLabel: 'Savepoint & switch with stash',
          danger: false,
          onConfirm: () => doSavepointAndSwitchBranch(name),
        });
        return;
      }
      showError('Cannot Switch Branch', err);
    }
  }

  function requestDeleteBranch(name) {
    const safeCmd = `git branch -d ${formatGitArg(name)}`;
    showConfirm({
      title: `Delete branch "${name}"?`,
      body: `Creates a safety savepoint ("pre-branch-delete/${name}") recording the branch tip commit, then runs safe delete. Unmerged branches will prompt before force-deleting.`,
      commands: ['git stash create (+ savepoint)', safeCmd],
      confirmLabel: 'Savepoint & Delete',
      danger: true,
      onConfirm: async () => {
        try {
          const res = await api().DeleteBranch(state.repoPath, name, false, '');
          if (res.needsForce) {
            showConfirm({
              title: `Branch "${name}" is not fully merged`,
              body: `Git refused safe delete:\n${res.gitReason}\n\nForce delete anyway? Reuses savepoint "${res.savepointLabel}" so Undo can recreate the branch.`,
              commands: [res.forceCmd],
              confirmLabel: 'Force Delete (reuse savepoint)',
              danger: true,
              onConfirm: async () => {
                try {
                  const forceRes = await api().DeleteBranch(state.repoPath, name, true, res.savepointId || '');
                  if (forceRes.action) recordAction(forceRes.action);
                  await refreshAll();
                } catch (err) {
                  showError('Force Delete Failed', err);
                }
              },
            });
            return;
          }
          if (res.action) recordAction(res.action);
          await refreshAll();
        } catch (err) {
          showError('Delete Branch Failed', err);
        }
      },
    });
  }

  async function doCreateBranch() {
    const name = $('input-new-branch').value.trim();
    if (!name || !state.repoPath) return;
    try {
      const res = await api().CreateBranch(state.repoPath, name);
      $('input-new-branch').value = '';
      $('new-branch-row').classList.add('hidden');
      recordAction(res);
      await refreshAll();
    } catch (err) {
      showError('Create Branch Failed', err);
    }
  }

  // Log View (Graph + Search + Filter)
  const GRAPH_PALETTE = ['#4c8dff', '#3fb950', '#d29922', '#a371f7', '#f85149', '#39c5cf', '#f778ba', '#ffa657'];

  async function refreshLog(append = false) {
    if (!state.repoPath) return;
    try {
      const skip = append ? state.commits.length : 0;
      const res = await api().GetGraphLog(state.repoPath, 100, skip);
      if (append) {
        state.commits = state.commits.concat(res.commits || []);
      } else {
        state.commits = res.commits || [];
        state.logSearchAllMode = false;
      }
      state.logHasMore = Boolean(res.hasMore);
      if (res.command) setCommandPreview(res.command);
      populateAuthorFilter();
      renderLog();
    } catch (err) {
      showError('Log Error', err);
    }
  }

  function populateAuthorFilter() {
    const sel = $('log-author-select');
    const prev = sel.value;
    const authors = Array.from(new Set(state.commits.map((c) => c.author).filter(Boolean))).sort();
    sel.innerHTML = '<option value="">All authors</option>' +
      authors.map((a) => `<option value="${escapeAttr(a)}">${escapeHtml(a)}</option>`).join('');
    if (authors.includes(prev)) {
      sel.value = prev;
    }
  }

  function getFilteredCommits() {
    const q = state.logFilterText.trim().toLowerCase();
    const author = state.logFilterAuthor;
    if (!q && !author) return state.commits;
    return state.commits.filter((c) => {
      if (author && c.author !== author) return false;
      if (!q) return true;
      return (
        (c.summary || '').toLowerCase().includes(q) ||
        (c.author || '').toLowerCase().includes(q) ||
        (c.email || '').toLowerCase().includes(q) ||
        (c.hash || '').toLowerCase().startsWith(q)
      );
    });
  }

  function computeGraphLayout(visibleCommits, allCommits, isFiltered) {
    const visibleSet = new Set(visibleCommits.map((c) => c.hash));
    const allMap = new Map(allCommits.map((c) => [c.hash, c]));

    // Map each visible commit to its effective visible parent(s) when filtered.
    function resolveEffectiveParents(c) {
      if (!isFiltered) {
        return (c.parents || []).map((p) => ({ hash: p, dashed: false }));
      }
      const out = [];
      for (const p of (c.parents || [])) {
        if (visibleSet.has(p)) {
          out.push({ hash: p, dashed: false });
        } else {
          // Walk first-parent chain to find next visible ancestor.
          let cur = allMap.get(p);
          let steps = 0;
          while (cur && !visibleSet.has(cur.hash) && steps < 200) {
            const nextP = (cur.parents && cur.parents[0]) || '';
            cur = nextP ? allMap.get(nextP) : null;
            steps++;
          }
          if (cur && visibleSet.has(cur.hash)) {
            out.push({ hash: cur.hash, dashed: true });
          } else {
            out.push({ hash: p, dashed: true });
          }
        }
      }
      return out;
    }

    const activeLanes = [];
    const rows = [];
    let maxLanes = 1;

    for (const c of visibleCommits) {
      const matchingIndices = [];
      for (let i = 0; i < activeLanes.length; i++) {
        if (activeLanes[i] === c.hash) matchingIndices.push(i);
      }

      let myLane;
      const incomingEdges = [];
      if (matchingIndices.length > 0) {
        myLane = matchingIndices[0];
        for (let k = 1; k < matchingIndices.length; k++) {
          incomingEdges.push({ fromLane: matchingIndices[k], toLane: myLane });
          activeLanes[matchingIndices[k]] = null;
        }
      } else {
        const freeIdx = activeLanes.indexOf(null);
        if (freeIdx >= 0) {
          myLane = freeIdx;
        } else {
          myLane = activeLanes.length;
          activeLanes.push(null);
        }
      }

      // Lanes passing straight through this row.
      const straightLanes = [];
      for (let i = 0; i < activeLanes.length; i++) {
        if (i !== myLane && activeLanes[i] !== null) {
          straightLanes.push(i);
        }
      }

      activeLanes[myLane] = null;

      const effParents = resolveEffectiveParents(c);
      const outgoingEdges = [];
      effParents.forEach((pObj, pIdx) => {
        const pHash = pObj.hash;
        const existingLane = activeLanes.indexOf(pHash);
        let targetLane;
        if (existingLane >= 0) {
          targetLane = existingLane;
        } else if (pIdx === 0 && activeLanes[myLane] === null) {
          targetLane = myLane;
          activeLanes[myLane] = pHash;
        } else {
          const free = activeLanes.indexOf(null);
          targetLane = free >= 0 ? free : activeLanes.length;
          activeLanes[targetLane] = pHash;
        }
        const isLoaded = visibleSet.has(pHash) || allMap.has(pHash);
        outgoingEdges.push({
          fromLane: myLane,
          toLane: targetLane,
          dashed: pObj.dashed || !isLoaded,
        });
      });

      while (activeLanes.length > 0 && activeLanes[activeLanes.length - 1] === null) {
        activeLanes.pop();
      }
      maxLanes = Math.max(maxLanes, myLane + 1, activeLanes.length);

      rows.push({
        commit: c,
        myLane,
        isMerge: (c.parents || []).length > 1,
        straightLanes,
        incomingEdges,
        outgoingEdges,
      });
    }

    return { rows, maxLanes };
  }

  function renderGraphSvg(row, maxLanes) {
    const laneW = 14;
    const h = 30;
    const cy = 15;
    const w = Math.max(24, maxLanes * laneW + 8);
    const laneX = (lane) => lane * laneW + 10;
    const laneColor = (lane) => GRAPH_PALETTE[lane % GRAPH_PALETTE.length];

    let paths = '';
    for (const lane of row.straightLanes) {
      const x = laneX(lane);
      paths += `<line x1="${x}" y1="0" x2="${x}" y2="${h}" stroke="${laneColor(lane)}" stroke-width="2" />`;
    }
    for (const edge of row.incomingEdges) {
      const x1 = laneX(edge.fromLane);
      const x2 = laneX(edge.toLane);
      paths += `<path d="M ${x1} 0 C ${x1} ${cy * 0.6}, ${x2} ${cy * 0.4}, ${x2} ${cy}" fill="none" stroke="${laneColor(edge.fromLane)}" stroke-width="2" />`;
    }
    for (const edge of row.outgoingEdges) {
      const x1 = laneX(edge.fromLane);
      const x2 = laneX(edge.toLane);
      const dash = edge.dashed ? 'stroke-dasharray="3,3"' : '';
      const color = edge.toLane === edge.fromLane ? laneColor(edge.fromLane) : laneColor(edge.toLane);
      paths += `<path d="M ${x1} ${cy} C ${x1} ${cy + 8}, ${x2} ${cy + 6}, ${x2} ${h}" fill="none" stroke="${color}" stroke-width="2" ${dash} />`;
    }

    const cx = laneX(row.myLane);
    const dotColor = row.commit.isHead ? '#4c8dff' : laneColor(row.myLane);
    const dot = row.isMerge
      ? `<circle cx="${cx}" cy="${cy}" r="4.5" fill="#0f1117" stroke="${dotColor}" stroke-width="2.5" />`
      : `<circle cx="${cx}" cy="${cy}" r="4" fill="${dotColor}" />`;

    return `<svg class="graph-svg" width="${w}" height="${h}" viewBox="0 0 ${w} ${h}">${paths}${dot}</svg>`;
  }

  function renderLog() {
    const ul = $('log-list');
    const filtered = getFilteredCommits();
    const isFiltered = Boolean(state.logFilterText.trim() || state.logFilterAuthor);

    $('log-count-line').textContent = `showing ${filtered.length} of ${state.commits.length} loaded commits`;
    $('log-search-banner').classList.toggle('hidden', !state.logSearchAllMode);

    const loadMoreWrap = $('log-load-more-wrap');
    if (state.logHasMore && !state.logSearchAllMode) {
      loadMoreWrap.classList.remove('hidden');
      $('btn-log-load-more').dataset.cmd = `git log --branches --tags --remotes HEAD -n100 --skip=${state.commits.length} --pretty=format:%H%x1f%h%x1f%P%x1f%D%x1f%s%x1f%an%x1f%ae%x1f%ar%x1f%at%x1e`;
    } else {
      loadMoreWrap.classList.add('hidden');
    }

    if (filtered.length === 0) {
      ul.innerHTML = '<li class="empty-state">No commits match the current filter.</li>';
      if (state.selectedCommitHash) {
        state.selectedCommitHash = null;
        state.selectedCommitFile = null;
        clearDiffViewer('No commits match the current filter.');
      }
      return;
    }

    if (isFiltered && state.selectedCommitHash && !filtered.some((c) => c.hash === state.selectedCommitHash)) {
      selectCommit(filtered[0].hash);
      return;
    }

    const { rows, maxLanes } = computeGraphLayout(filtered, state.commits, isFiltered);

    ul.innerHTML = rows.map((row) => {
      const c = row.commit;
      const svg = renderGraphSvg(row, maxLanes);
      const refsHtml = (c.refs || []).map((r) => {
        const isHeadBranch = c.isHead && r === state.status?.branch;
        return `<span class="ref-pill ${isHeadBranch ? 'ref-head' : ''}">${escapeHtml(r)}</span>`;
      }).join('');
      return `
        <li class="log-row ${c.hash === state.selectedCommitHash ? 'selected' : ''}" data-commit-hash="${escapeAttr(c.hash)}" data-cmd="${escapeAttr(`git show --pretty=format: ${c.hash}`)}">
          ${svg}
          <span class="log-hash">${escapeHtml(c.shortHash)}</span>
          ${refsHtml}
          <span class="log-summary">${escapeHtml(c.summary)}</span>
          <span class="log-meta">${escapeHtml(c.author)} · ${escapeHtml(c.relativeTime)}</span>
          <button class="btn btn-xs btn-secondary" data-reset-hash="${escapeAttr(c.hash)}" data-cmd="${escapeAttr(`Preview: choose reset mode for ${c.shortHash}`)}">Reset to here</button>
        </li>
      `;
    }).join('');

    ul.querySelectorAll('[data-commit-hash]').forEach((li) => {
      li.addEventListener('click', (e) => {
        if (e.target.closest('[data-reset-hash]')) return;
        selectCommit(li.dataset.commitHash);
      });
    });

    ul.querySelectorAll('[data-reset-hash]').forEach((btn) => {
      btn.addEventListener('click', (e) => {
        e.stopPropagation();
        openResetModal(btn.dataset.resetHash);
      });
    });
  }

  function buildSearchAllCommand(query, author) {
    const parts = ['git', 'log', '--branches', '--tags', '--remotes', 'HEAD', '-n200', '-i'];
    if (query) parts.push(`--grep=${formatGitArg(query)}`);
    if (author) parts.push(`--author=${formatGitArg(author)}`);
    parts.push('--pretty=format:%H%x1f%h%x1f%P%x1f%D%x1f%s%x1f%an%x1f%ae%x1f%ar%x1f%at%x1e');
    return parts.join(' ');
  }

  function updateSearchAllCmdPreview() {
    const query = $('log-search-input').value.trim();
    const author = $('log-author-select').value;
    $('btn-log-search-all').dataset.cmd = buildSearchAllCommand(query, author);
  }

  async function runSearchAllHistory() {
    if (!state.repoPath) return;
    const query = $('log-search-input').value.trim();
    const author = $('log-author-select').value;
    try {
      const res = await api().SearchAllHistory(state.repoPath, query, author);
      state.commits = res.commits || [];
      state.logHasMore = false;
      state.logSearchAllMode = true;
      state.logFilterText = '';
      state.logFilterAuthor = '';
      if (res.command) setCommandPreview(res.command);
      renderLog();
      if (state.commits.length > 0) {
        await selectCommit(state.commits[0].hash);
      } else {
        state.selectedCommitHash = null;
        clearDiffViewer('No matching commits found in full history.');
      }
    } catch (err) {
      showError('Search All History Failed', err);
    }
  }

  // Per-File History
  async function openFileHistory(path) {
    state.view = 'file-history';
    document.querySelectorAll('.nav-btn').forEach((b) => b.classList.remove('active'));
    $('view-status').classList.add('hidden');
    $('view-log').classList.add('hidden');
    $('view-savepoints').classList.add('hidden');
    $('view-file-history').classList.remove('hidden');
    $('center-title').textContent = `File History: ${path}`;
    $('fh-title').textContent = path;
    $('file-history-list').innerHTML = '<li class="empty-state">Loading file history…</li>';

    try {
      const res = await api().GetFileHistory(state.repoPath, path);
      state.fileHistory = { path, entries: res.entries || [], selectedHash: '' };
      if (res.command) setCommandPreview(res.command);
      renderFileHistory();
      if (state.fileHistory.entries.length > 0) {
        const first = state.fileHistory.entries[0];
        await selectFileHistoryCommit(first.hash, first.pathAtCommit);
      } else {
        clearDiffViewer('No commit history found for this file.');
      }
    } catch (err) {
      showError('File History Failed', err);
    }
  }

  function renderFileHistory() {
    const ul = $('file-history-list');
    const entries = state.fileHistory.entries || [];
    if (entries.length === 0) {
      ul.innerHTML = '<li class="empty-state">No commits found for this file.</li>';
      return;
    }
    ul.innerHTML = entries.map((e) => {
      const renameHtml = e.renamedFrom ? `<span class="rename-note">(renamed from ${escapeHtml(e.renamedFrom)})</span>` : '';
      const statsHtml = e.isBinary ? '<span class="muted">bin</span>' : `<span class="stat-add">+${e.added}</span> <span class="stat-del">-${e.deleted}</span>`;
      return `
        <li class="log-row ${e.hash === state.fileHistory.selectedHash ? 'selected' : ''}" data-fh-hash="${escapeAttr(e.hash)}" data-fh-path="${escapeAttr(e.pathAtCommit)}" data-cmd="${escapeAttr(`git show --pretty=format: ${e.hash} -- ${formatGitArg(e.pathAtCommit)}`)}">
          <span class="log-hash">${escapeHtml(e.shortHash)}</span>
          <span class="log-summary">${escapeHtml(e.summary)} ${renameHtml}</span>
          <span class="file-stats">${statsHtml}</span>
          <span class="log-meta">${escapeHtml(e.author)} · ${escapeHtml(e.relativeTime)}</span>
          <button class="btn btn-xs btn-secondary" data-view-file-hash="${escapeAttr(e.hash)}" data-view-file-path="${escapeAttr(e.pathAtCommit)}" data-cmd="${escapeAttr(`git show ${e.hash}:${e.pathAtCommit}`)}">View file at this commit</button>
        </li>
      `;
    }).join('');

    ul.querySelectorAll('[data-fh-hash]').forEach((li) => {
      li.addEventListener('click', (e) => {
        if (e.target.closest('[data-view-file-hash]')) return;
        selectFileHistoryCommit(li.dataset.fhHash, li.dataset.fhPath);
      });
    });

    ul.querySelectorAll('[data-view-file-hash]').forEach((btn) => {
      btn.addEventListener('click', (e) => {
        e.stopPropagation();
        viewFileAtCommit(btn.dataset.viewFileHash, btn.dataset.viewFilePath);
      });
    });
  }

  async function selectFileHistoryCommit(hash, pathAtCommit) {
    state.fileHistory.selectedHash = hash;
    state.rightMode = 'diff';
    updateRightPaneToolbar();
    renderFileHistory();
    $('right-pane').classList.remove('collapsed');
    $('diff-title').textContent = `${pathAtCommit} @ ${hash.slice(0, 7)}`;
    try {
      const detail = await api().GetCommitFileDiff(state.repoPath, hash, pathAtCommit);
      if (detail.command) setCommandPreview(detail.command);
      const diffs = detail.diffs || [];
      if (detail.renameInfo && (diffs.length === 0 || !diffs[0].hunks || diffs[0].hunks.length === 0)) {
        $('diff-content').innerHTML = `<div class="rename-banner">${escapeHtml(detail.renameInfo)}</div><div class="empty-state">File renamed, content unchanged.</div>`;
        return;
      }
      renderDiffFiles(diffs, 'log');
      if (detail.renameInfo) {
        $('diff-content').insertAdjacentHTML('afterbegin', `<div class="rename-banner">${escapeHtml(detail.renameInfo)}</div>`);
      }
    } catch (err) {
      showError('File Diff at Commit Failed', err);
    }
  }

  async function viewFileAtCommit(hash, pathAtCommit) {
    state.fileHistory.selectedHash = hash;
    state.rightMode = 'file-content';
    updateRightPaneToolbar();
    renderFileHistory();
    $('right-pane').classList.remove('collapsed');
    $('diff-title').textContent = `${pathAtCommit} @ ${hash.slice(0, 7)} (read-only)`;
    try {
      const res = await api().GetFileAtCommit(state.repoPath, hash, pathAtCommit);
      if (res.command) setCommandPreview(res.command);
      if (res.isBinary) {
        $('diff-content').innerHTML = '<div class="empty-state">Binary file — cannot display as text.</div>';
        return;
      }
      const rows = (res.lines || []).map((line, i) => `
        <tr class="diff-line-row"><td class="diff-ln">${i + 1}</td><td>${escapeHtml(line)}</td></tr>
      `).join('');
      $('diff-content').innerHTML = `<div class="diff-lines-scroll"><table class="diff-table"><tbody>${rows}</tbody></table></div>`;
    } catch (err) {
      showError('View File at Commit Failed', err);
    }
  }

  async function openResetModal(hash) {
    try {
      const preview = await api().PreviewReset(state.repoPath, hash);
      state.resetTargetHash = preview.targetHash;
      $('reset-modal-title').textContent = `Reset to ${preview.shortHash}`;
      $('reset-modal-summary').textContent = `Affects ${preview.commitCount} commit(s) and ${preview.dirtyCount} dirty file(s).`;
      $('reset-cmd-soft').textContent = preview.softCommand;
      $('reset-cmd-mixed').textContent = preview.mixedCommand;
      $('reset-cmd-hard').textContent = preview.hardCommand;
      $('btn-reset-soft').dataset.cmd = preview.softCommand;
      $('btn-reset-mixed').dataset.cmd = preview.mixedCommand;
      $('btn-reset-hard').dataset.cmd = preview.hardCommand;
      setCommandPreview(preview.softCommand);
      $('reset-modal-overlay').classList.remove('hidden');
    } catch (err) {
      showError('Reset Preview Failed', err);
    }
  }

  async function executeReset(mode) {
    if (!state.resetTargetHash || !state.repoPath) return;
    const target = state.resetTargetHash;
    $('reset-modal-overlay').classList.add('hidden');
    state.resetTargetHash = null;
    if (mode === 'mixed' || mode === 'hard') {
      showBusy('Resetting Repository', `Creating pre-reset savepoint & running ${mode} reset…`);
    }
    try {
      const res = await api().ResetToCommit(state.repoPath, target, mode);
      applyRestoredCommitMessage(res);
      recordAction(res);
      await refreshAll();
      if (state.view === 'log') {
        if (state.commits.length > 0) {
          await selectCommit(state.commits[0].hash);
        } else {
          state.selectedCommitHash = null;
          clearDiffViewer('No commits in this repository yet.');
        }
      } else if (state.view === 'review') {
        await refreshReview();
      } else if (state.view === 'conflicts') {
        await syncViewerAfterSwitch();
      } else {
        await syncSelectedDiff();
      }
    } catch (err) {
      showError('Reset Failed', err);
    } finally {
      hideBusy();
    }
  }

  async function selectCommit(hash) {
    state.selectedCommitHash = hash;
    state.selectedCommitFile = null;
    state.rightMode = 'diff';
    updateRightPaneToolbar();
    renderLog();
    $('right-pane').classList.remove('collapsed');
    $('diff-title').textContent = `Commit ${hash.slice(0, 7)}`;
    try {
      const detail = await api().GetCommitDetail(state.repoPath, hash);
      if (detail.command) setCommandPreview(detail.command);

      const isMerge = (detail.parents || []).length > 1;
      const parentsHtml = isMerge
        ? `<div class="commit-parents-bar"><span>Parents:</span>${detail.parents.map((p, idx) =>
            `${idx > 0 ? '<span>·</span>' : ''}<span class="parent-link" data-jump-parent="${escapeAttr(p)}" data-cmd="${escapeAttr(`git show --pretty=format: ${p}`)}">${escapeHtml(p.slice(0, 7))}</span>`
          ).join('')}</div>`
        : '';

      const filesBox = detail.files && detail.files.length > 0
        ? `<div class="commit-files-box">${parentsHtml}<h3>Changed Files (${detail.files.length})</h3>${detail.files.map((f) => {
            const fileCmd = isMerge
              ? `git diff ${hash}^1 ${hash} -- ${formatGitArg(f.path)}`
              : `git show --pretty=format: ${hash} -- ${formatGitArg(f.path)}`;
            return `
              <div class="commit-stat-row clickable" data-commit-file="${escapeAttr(f.path)}" data-cmd="${escapeAttr(fileCmd)}">
                <span>${escapeHtml(f.path)}</span>
                <span class="file-actions">
                  <span>${f.isBinary ? 'bin' : `<span class="stat-add">+${f.added}</span> <span class="stat-del">-${f.deleted}</span>`}</span>
                  <button class="btn btn-xs btn-secondary" data-cf-view="${escapeAttr(f.path)}" data-cmd="${escapeAttr(`git show ${hash}:${f.path}`)}">View file</button>
                </span>
              </div>`;
          }).join('')}</div>`
        : parentsHtml;

      renderDiffFiles(detail.diffs || [], 'log');
      if (filesBox) {
        $('diff-content').insertAdjacentHTML('afterbegin', filesBox);
      }

      $('diff-content').querySelectorAll('[data-jump-parent]').forEach((el) => {
        el.addEventListener('click', () => selectCommit(el.dataset.jumpParent));
      });
      $('diff-content').querySelectorAll('[data-commit-file]').forEach((row) => {
        row.addEventListener('click', (e) => {
          if (e.target.closest('[data-cf-view]')) return;
          openCommitFileView(hash, row.dataset.commitFile, isMerge);
        });
      });
      $('diff-content').querySelectorAll('[data-cf-view]').forEach((btn) => {
        btn.addEventListener('click', (e) => {
          e.stopPropagation();
          state.selectedCommitFile = { hash, shortHash: hash.slice(0, 7), path: btn.dataset.cfView, isMerge };
          viewFileAtCommit(hash, btn.dataset.cfView);
        });
      });
    } catch (err) {
      showError('Commit Detail Error', err);
    }
  }

  async function openCommitFileView(hash, path, isMerge) {
    state.selectedCommitFile = { hash, shortHash: hash.slice(0, 7), path, isMerge };
    state.rightMode = 'diff';
    updateRightPaneToolbar();
    $('right-pane').classList.remove('collapsed');
    $('diff-title').textContent = `${path} @ ${hash.slice(0, 7)}`;
    try {
      const detail = await api().GetCommitFileDiff(state.repoPath, hash, path);
      if (detail.command) setCommandPreview(detail.command);
      renderDiffFiles(detail.diffs || [], 'log');
    } catch (err) {
      showError('Commit File Diff Error', err);
    }
  }

  // Savepoints
  async function refreshSavepoints() {
    if (!state.repoPath) return;
    try {
      const meta = await api().ListSavepointsWithMeta(state.repoPath);
      state.savepointMeta = meta;
      state.savepoints = meta.savepoints || [];
      $('nav-sp-badge').textContent = String(meta.totalCount || 0);
      updateQuickReviewButtons();
      $('sp-summary-text').textContent = `${meta.totalCount || 0} savepoint(s) · ${meta.totalSizeText || '0 B'} untracked snapshots (stash storage not counted)`;
      const cleanupBtn = $('btn-cleanup-expired');
      if (meta.expiredCount > 0) {
        cleanupBtn.textContent = `Cleanup Expired (${meta.expiredCount})`;
        cleanupBtn.classList.remove('hidden');
      } else {
        cleanupBtn.classList.add('hidden');
      }
      renderSavepoints();
    } catch (err) {
      showError('Savepoints Error', err);
    }
  }

  function renderSavepoints() {
    const ul = $('savepoint-list');
    if (state.savepoints.length === 0) {
      ul.innerHTML = '<li class="empty-state">No savepoints created for this repository yet.</li>';
      return;
    }
    ul.innerHTML = state.savepoints.map((sp) => {
      const autoTag = sp.isAuto ? '<span class="tag-auto">auto</span>' : '';
      const expiredTag = sp.expired ? '<span class="tag-expired">expired</span>' : '';
      return `
        <li class="sp-row" data-sp-id="${escapeAttr(sp.id)}">
          <div>
            <div>
              <strong class="sp-label-text">${escapeHtml(sp.label)}</strong>${autoTag}${expiredTag}
              <span class="log-hash">${escapeHtml(sp.shortHead)}</span>
              <span class="muted">(${escapeHtml(sp.branch)})</span>
            </div>
            <div class="muted">${escapeHtml(sp.displayTime)} · ${sp.stashHash ? 'tracked changes captured' : 'clean tracked'} · ${(sp.untrackedFiles || []).length} untracked</div>
          </div>
          <div class="sp-actions">
            <button class="btn btn-sm btn-secondary" data-restore-sp="${escapeAttr(sp.id)}" data-cmd="${escapeAttr(`Preview: inspect restore plan for savepoint ${sp.label}`)}">Restore</button>
            <button class="btn btn-sm btn-secondary" data-rename-sp="${escapeAttr(sp.id)}" data-cmd="${escapeAttr(`Preview: rename savepoint ${sp.label}`)}">Rename</button>
            <button class="btn btn-sm btn-danger" data-delete-sp="${escapeAttr(sp.id)}" data-cmd="${escapeAttr(`Preview: delete savepoint ${sp.label}`)}">Delete</button>
          </div>
        </li>
      `;
    }).join('');

    ul.querySelectorAll('[data-restore-sp]').forEach((btn) => {
      btn.addEventListener('click', () => previewAndConfirmRestore(btn.dataset.restoreSp));
    });
    ul.querySelectorAll('[data-rename-sp]').forEach((btn) => {
      btn.addEventListener('click', () => startInlineRenameSavepoint(btn.dataset.renameSp));
    });
    ul.querySelectorAll('[data-delete-sp]').forEach((btn) => {
      btn.addEventListener('click', () => previewAndConfirmDeleteSavepoint(btn.dataset.deleteSp));
    });
  }

  function startInlineRenameSavepoint(id) {
    const sp = state.savepoints.find((s) => s.id === id);
    const row = document.querySelector(`[data-sp-id="${CSS.escape(id)}"]`);
    if (!sp || !row) return;
    const labelEl = row.querySelector('.sp-label-text');
    if (!labelEl) return;

    const input = document.createElement('input');
    input.type = 'text';
    input.className = 'sp-rename-input';
    input.value = sp.label;
    labelEl.replaceWith(input);
    input.focus();
    input.select();

    let submitted = false;
    const commitRename = async () => {
      if (submitted) return;
      submitted = true;
      const next = input.value.trim();
      if (!next || next === sp.label) {
        renderSavepoints();
        return;
      }
      try {
        const res = await api().RenameSavepoint(state.repoPath, id, next);
        recordAction(res);
        await refreshSavepoints();
      } catch (err) {
        showError('Rename Savepoint Failed', err);
        renderSavepoints();
      }
    };

    input.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        e.preventDefault();
        commitRename();
      } else if (e.key === 'Escape') {
        submitted = true;
        renderSavepoints();
      }
    });
    input.addEventListener('blur', commitRename);
  }

  async function previewAndConfirmDeleteSavepoint(id) {
    try {
      const preview = await api().PreviewDeleteSavepoint(state.repoPath, id);
      showConfirm({
        title: `Delete Savepoint "${preview.savepoint.label}"?`,
        body: preview.summary,
        commands: preview.commands || [],
        confirmLabel: 'Delete Savepoint',
        danger: true,
        onConfirm: async () => {
          try {
            const res = await api().DeleteSavepoint(state.repoPath, id);
            recordAction(res);
            await refreshSavepoints();
          } catch (err) {
            showError('Delete Savepoint Failed', err);
          }
        },
      });
    } catch (err) {
      showError('Preview Delete Failed', err);
    }
  }

  async function doCreateSavepoint(label = '') {
    if (!state.repoPath) return;
    showBusy('Creating Savepoint', 'Snapshotting tracked & untracked files…');
    try {
      const res = await api().CreateSavepoint(state.repoPath, label);
      $('input-sp-label').value = '';
      recordAction(res);
      await refreshSavepoints();
    } catch (err) {
      showError('Create Savepoint Failed', err);
    } finally {
      hideBusy();
    }
  }

  async function previewAndConfirmRestore(id) {
    try {
      const preview = await api().PreviewRestoreSavepoint(state.repoPath, id);
      const affected = [
        ...(preview.files || []).map((f) => `${f.path} (+${f.added} -${f.deleted})`),
        ...(preview.untrackedFiles || []).map((u) => `${u} (untracked)`),
      ];
      showConfirm({
        title: `Restore Savepoint "${preview.savepoint.label}"?`,
        body: preview.summary,
        branchMoveWarning: preview.branchMoveWarning || '',
        files: affected,
        commands: preview.commands || [],
        confirmLabel: 'Create Pre-Restore Savepoint & Restore',
        danger: true,
        onConfirm: async () => {
          showBusy('Restoring Savepoint', 'Creating pre-restore savepoint & restoring state…');
          try {
            const res = await api().RestoreSavepoint(state.repoPath, id);
            recordAction(res);
            await refreshAll();
            if (res.hasConflicts) {
              state.conflicts.savepointId = '';
              await switchView('conflicts');
              showError('Savepoint Restored with Conflicts', res.message);
            } else {
              await syncSelectedDiff();
            }
          } catch (err) {
            showError('Restore Savepoint Failed', err);
          } finally {
            hideBusy();
          }
        },
      });
    } catch (err) {
      showError('Preview Savepoint Failed', err);
    }
  }

  // Review Mode & Quick Action
  function updateQuickReviewButtons() {
    const hasSp = state.savepoints && state.savepoints.length > 0;
    const text = hasSp
      ? 'Review changes since last savepoint'
      : 'Create savepoint & start review baseline';
    const statusBtn = $('btn-quick-review-status');
    const spBtn = $('btn-quick-review-sp');
    if (state.repoPath) {
      statusBtn.classList.remove('hidden');
      statusBtn.textContent = text;
      statusBtn.dataset.cmd = hasSp ? 'Preview: review changes since last savepoint' : 'git stash create';
    } else {
      statusBtn.classList.add('hidden');
    }
    spBtn.textContent = text;
    spBtn.dataset.cmd = hasSp ? 'Preview: review changes since last savepoint' : 'git stash create';
  }

  async function quickReviewChanges() {
    if (!state.repoPath) return;
    if (!state.savepoints || state.savepoints.length === 0) {
      const ts = new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19);
      const label = `review-baseline/${ts}`;
      showBusy('Creating Review Baseline', `Creating savepoint ${label}…`);
      try {
        const res = await api().CreateSavepoint(state.repoPath, label);
        recordAction(res);
        await refreshSavepoints();
      } catch (err) {
        showError('Create Baseline Failed', err);
        hideBusy();
        return;
      } finally {
        hideBusy();
      }
    }
    state.review.baselineKey = 'last';
    await switchView('review');
  }

  function populateReviewBaselineSelect(activeKey) {
    const sel = $('review-baseline-select');
    const opts = [];
    if (state.savepoints && state.savepoints.length > 0) {
      for (const sp of state.savepoints) {
        opts.push(`<option value="sp:${escapeAttr(sp.id)}">${escapeHtml(sp.label)} (${escapeHtml(sp.shortHead)} · ${escapeHtml(sp.displayTime)})</option>`);
      }
    }
    opts.push('<option value="head">HEAD (working tree)</option>');
    sel.innerHTML = opts.join('');
    sel.value = activeKey;
  }

  async function refreshReview() {
    if (!state.repoPath) return;
    try {
      const summary = await api().GetReviewSummary(state.repoPath, state.review.baselineKey || '');
      state.review.summary = summary;
      state.review.baselineKey = summary.baselineKey;
      $('nav-review-badge').textContent = String(summary.totalFiles || 0);
      populateReviewBaselineSelect(summary.baselineKey);
      await renderReview();
    } catch (err) {
      showError('Review Load Failed', err);
    }
  }

  async function renderReview() {
    const s = state.review.summary;
    if (!s) return;
    const timePart = s.baselineTime ? ` (${s.baselineTime})` : '';
    const keptText = s.keptHunks > 0 ? ` · kept: ${s.keptHunks} hunk(s)` : '';
    $('review-summary-meta').textContent = `${s.baselineLabel}${timePart} · ${s.filesChanged} modified, ${s.filesAdded} added, ${s.filesDeleted} deleted · +${s.totalAdded} -${s.totalDeleted}${keptText}`;
    $('review-progress-text').textContent = `Reviewed ${s.reviewedCount} of ${s.TotalFiles ?? s.totalFiles} files`;

    const ul = $('review-file-list');
    const empty = $('review-empty-state');
    $('btn-review-keep-all').disabled = s.files.length === 0;
    $('btn-review-revert-all').disabled = s.files.length === 0;
    if (s.files.length > 0) {
      $('btn-review-keep-all').dataset.cmd = `git add -A -- ${s.files.map((f) => formatGitArg(f.path)).join(' ')}`;
    } else {
      $('btn-review-keep-all').dataset.cmd = 'Preview: no review files to stage';
    }

    if (s.files.length === 0) {
      state.review.selectedFile = null;
      ul.classList.add('hidden');
      empty.classList.remove('hidden');
      $('review-empty-text').textContent = `No changes since ${s.baselineLabel}. Your tree matches the ${s.isSavepoint ? 'savepoint' : 'baseline'}.`;
      clearDiffViewer(`No changes since ${s.baselineLabel}.`);
      return;
    }

    ul.classList.remove('hidden');
    empty.classList.add('hidden');

    ul.innerHTML = s.files.map((f) => {
      const sel = state.review.selectedFile && state.review.selectedFile.path === f.path;
      const statsHtml = f.isBinary ? '<span class="muted">bin</span>' : `<span class="stat-add">+${f.added}</span><span class="stat-del">-${f.deleted}</span>`;
      const keepCmd = f.source === 'untracked_del' ? `git rm -- ${formatGitArg(f.path)}` : `git add -- ${formatGitArg(f.path)}`;
      return `
        <li class="file-row ${sel ? 'selected' : ''} ${f.reviewed ? 'reviewed-row' : ''}" data-rev-path="${escapeAttr(f.path)}" data-rev-source="${escapeAttr(f.source)}" data-cmd="${escapeAttr(`Preview: review diff for ${f.path}`)}">
          <input type="checkbox" class="review-check" data-rev-check="${escapeAttr(f.path)}" data-rev-hash="${escapeAttr(f.diffHash)}" ${f.reviewed ? 'checked' : ''} title="Mark reviewed" />
          <span class="status-icon st-${escapeAttr(f.status)}">${escapeHtml(f.status)}</span>
          <span class="file-path" title="${escapeAttr(f.path)}">${escapeHtml(f.path)}</span>
          <span class="file-stats">${statsHtml}</span>
          <span class="file-actions">
            <button class="btn btn-xs btn-primary" data-rev-keep="${escapeAttr(f.path)}" data-cmd="${escapeAttr(keepCmd)}">Keep file</button>
            <button class="btn btn-xs btn-danger" data-rev-revert="${escapeAttr(f.path)}" data-rev-source="${escapeAttr(f.source)}" data-cmd="${escapeAttr(`git restore --worktree -- ${formatGitArg(f.path)}`)}">Revert file</button>
          </span>
        </li>
      `;
    }).join('');

    ul.querySelectorAll('.file-row').forEach((row) => {
      row.addEventListener('click', (e) => {
        if (e.target.closest('button') || e.target.closest('input')) return;
        selectReviewFile(row.dataset.revPath, row.dataset.revSource);
      });
    });

    ul.querySelectorAll('[data-rev-check]').forEach((cb) => {
      cb.addEventListener('change', async (e) => {
        e.stopPropagation();
        await api().SetReviewMark(state.repoPath, cb.dataset.revCheck, cb.dataset.revHash, cb.checked);
        await refreshReview();
      });
    });

    ul.querySelectorAll('[data-rev-keep]').forEach((btn) => {
      btn.addEventListener('click', async (e) => {
        e.stopPropagation();
        try {
          const res = await api().StageFile(state.repoPath, btn.dataset.revKeep);
          recordAction(res);
          await refreshAll();
        } catch (err) {
          showError('Keep File Failed', err);
        }
      });
    });

    ul.querySelectorAll('[data-rev-revert]').forEach((btn) => {
      btn.addEventListener('click', (e) => {
        e.stopPropagation();
        confirmRevertReviewFile(btn.dataset.revRevert, btn.dataset.revSource);
      });
    });

    // Keep diff viewer synchronized with the current review file list.
    if (state.review.selectedFile) {
      const match = s.files.find((f) => f.path === state.review.selectedFile.path);
      if (match) {
        await loadReviewFileDiff(match.path, match.source);
      } else {
        await selectReviewFile(s.files[0].path, s.files[0].source);
      }
    }
  }

  async function selectReviewFile(path, source) {
    state.review.selectedFile = { path, source };
    await renderReview();
  }

  async function loadReviewFileDiff(path, source) {
    $('right-pane').classList.remove('collapsed');
    $('diff-title').textContent = `${path} (review vs ${state.review.summary?.baselineLabel || 'baseline'})`;
    try {
      const res = await api().GetReviewFileDiff(state.repoPath, state.review.baselineKey, path, source);
      if (res.command) setCommandPreview(res.command);
      renderDiffFiles([res.diff], source === 'tracked' ? 'review' : 'review_ro');
    } catch (err) {
      showError('Review Diff Error', err);
    }
  }

  async function keepReviewHunkWithCheck(path, hunkIndex) {
    try {
      const preview = await api().PreviewKeepReviewHunk(state.repoPath, state.review.baselineKey, path, hunkIndex);
      const runKeep = async () => {
        const res = await api().KeepReviewHunk(state.repoPath, state.review.baselineKey, path, hunkIndex);
        recordAction(res);
        await refreshAll();
      };
      if (preview.overlapped) {
        showConfirm({
          title: `Keep overlapping hunk in "${path}"?`,
          body: preview.warning,
          commands: preview.commands || [],
          confirmLabel: 'Stage Hunk Anyway',
          danger: false,
          onConfirm: async () => {
            try {
              await runKeep();
            } catch (err) {
              showError('Keep Hunk Failed', err);
            }
          },
        });
        return;
      }
      await runKeep();
    } catch (err) {
      showError('Keep Hunk Failed', err);
    }
  }

  function confirmRevertReviewHunk(path, hunkIndex) {
    const existingSpId = state.review.revertSavepoints[path] || '';
    const spNote = existingSpId
      ? 'Reuses the pre-review-revert savepoint already created for this file.'
      : 'Creates a pre-review-revert savepoint first so you can undo.';
    showConfirm({
      title: `Revert hunk #${hunkIndex + 1} in "${path}"?`,
      body: `Removes this hunk from your working tree. ${spNote}`,
      commands: existingSpId ? ['git apply --reverse -'] : ['git stash create (+ pre-review-revert savepoint)', 'git apply --reverse -'],
      confirmLabel: 'Revert Hunk',
      danger: true,
      onConfirm: async () => {
        try {
          const res = await api().RevertReviewHunk(state.repoPath, state.review.baselineKey, path, hunkIndex, existingSpId);
          if (res.savepoint && res.savepoint.id) state.review.revertSavepoints[path] = res.savepoint.id;
          recordAction(res);
          await refreshAll();
          if (state.review.selectedFile && state.review.selectedFile.path === path) {
            await selectReviewFile(path, state.review.selectedFile.source);
          }
        } catch (err) {
          showError('Revert Hunk Failed', err);
        }
      },
    });
  }

  function confirmRevertReviewFile(path, source) {
    const existingSpId = state.review.revertSavepoints[path] || '';
    const cmd = source === 'untracked_new' ? `rm ${path}` : `git restore --worktree -- ${formatGitArg(path)}`;
    showConfirm({
      title: `Revert "${path}" to baseline?`,
      body: existingSpId ? 'Restores the baseline version (reusing your pre-review-revert savepoint).' : 'Creates a pre-review-revert savepoint first, then restores the baseline version.',
      commands: existingSpId ? [cmd] : ['git stash create (+ pre-review-revert savepoint)', cmd],
      confirmLabel: 'Revert File',
      danger: true,
      onConfirm: async () => {
        try {
          const res = await api().RevertReviewFile(state.repoPath, state.review.baselineKey, path, source, existingSpId);
          if (res.savepoint && res.savepoint.id) state.review.revertSavepoints[path] = res.savepoint.id;
          recordAction(res);
          await refreshAll();
        } catch (err) {
          showError('Revert File Failed', err);
        }
      },
    });
  }

  function confirmKeepAllReview() {
    const files = state.review.summary?.files || [];
    if (files.length === 0) return;
    const paths = files.map((f) => f.path);
    const cmd = `git add -A -- ${paths.map(formatGitArg).join(' ')}`;
    showConfirm({
      title: `Keep (stage) all ${files.length} review file(s)?`,
      body: 'Stages only the files in the current review list. Untracked files outside this list are not touched.',
      files: paths,
      commands: [cmd],
      confirmLabel: 'Keep All (Review Scope)',
      danger: false,
      onConfirm: async () => {
        try {
          const res = await api().KeepAllReview(state.repoPath, paths);
          recordAction(res);
          await refreshAll();
        } catch (err) {
          showError('Keep All Failed', err);
        }
      },
    });
  }

  async function confirmRevertAllReview() {
    const s = state.review.summary;
    if (!s || s.files.length === 0) return;
    try {
      const preview = await api().PreviewRevertAllReview(state.repoPath, state.review.baselineKey);
      showConfirm({
        title: `Revert all ${s.files.length} file(s) to ${s.baselineLabel}?`,
        body: preview.summary || 'Creates a safety savepoint first, then restores the entire baseline state.',
        branchMoveWarning: preview.branchMoveWarning || '',
        files: s.files.map((f) => f.path),
        commands: preview.commands || [],
        confirmLabel: 'Create Savepoint & Revert All',
        danger: true,
        onConfirm: async () => {
          showBusy('Reverting All Changes', 'Creating safety savepoint & restoring baseline…');
          try {
            const res = await api().RevertAllReview(state.repoPath, state.review.baselineKey);
            recordAction(res);
            await refreshAll();
          } catch (err) {
            showError('Revert All Failed', err);
          } finally {
            hideBusy();
          }
        },
      });
    } catch (err) {
      showError('Preview Revert All Failed', err);
    }
  }

  // Conflict Resolver
  async function refreshConflicts() {
    if (!state.repoPath) return;
    try {
      const cf = await api().GetConflicts(state.repoPath);
      state.conflicts.status = cf;
      const count = (cf.files || []).length;
      $('nav-conflict-badge').textContent = String(count);
      $('nav-btn-conflicts').classList.toggle('hidden', count === 0 && state.view !== 'conflicts');
      updateCommitButtonState();
      if (state.view === 'conflicts') {
        renderConflicts();
      }
    } catch (err) {
      // Ignore if repo unborn
    }
  }

  function renderConflicts() {
    const cf = state.conflicts.status;
    if (!cf) return;
    const files = cf.files || [];
    const curBranch = cf.branch || 'current branch';
    $('conflict-header-text').textContent = files.length > 0
      ? `${files.length} Conflicted File(s) on ${curBranch}`
      : 'All conflicts resolved';

    const dropBtn = $('btn-drop-stash');
    if (files.length === 0 && state.conflicts.retainedStash) {
      dropBtn.classList.remove('hidden');
      dropBtn.disabled = false;
      dropBtn.dataset.cmd = `git stash drop ${state.conflicts.retainedStash}`;
    } else {
      dropBtn.classList.add('hidden');
      dropBtn.disabled = true;
    }

    const ul = $('conflict-list');
    const doneEl = $('conflict-resolved-state');
    if (files.length === 0) {
      ul.classList.add('hidden');
      doneEl.classList.remove('hidden');
      doneEl.innerHTML = state.conflicts.retainedStash
        ? '<p>All conflicts are resolved! You can now drop the retained stash above.</p>'
        : '<p>All conflicts are resolved! Retained stash dropped.</p>';
      return;
    }
    ul.classList.remove('hidden');
    doneEl.classList.add('hidden');

    ul.innerHTML = files.map((f) => `
      <li class="file-row" data-cf-path="${escapeAttr(f.path)}">
        <span class="status-icon st-D">${escapeHtml(f.indexCode + f.workCode)}</span>
        <span class="file-path" title="${escapeAttr(f.path)}">${escapeHtml(f.path)}</span>
        <span class="file-actions">
          <button class="btn btn-xs btn-primary" data-cf-act="ours" data-path="${escapeAttr(f.path)}" data-cmd="${escapeAttr(`git checkout --ours -- ${formatGitArg(f.path)} && git add -- ${formatGitArg(f.path)}`)}">Keep ${escapeHtml(curBranch)} version</button>
          <button class="btn btn-xs btn-secondary" data-cf-act="theirs" data-path="${escapeAttr(f.path)}" data-cmd="${escapeAttr(`git checkout --theirs -- ${formatGitArg(f.path)} && git add -- ${formatGitArg(f.path)}`)}">Keep incoming version</button>
          <button class="btn btn-xs btn-secondary" data-cf-act="open" data-path="${escapeAttr(f.path)}" data-cmd="${escapeAttr(`Preview: inspect conflict markers in ${f.path}`)}">Open diff</button>
          <button class="btn btn-xs btn-secondary" data-cf-act="manual" data-path="${escapeAttr(f.path)}" data-cmd="${escapeAttr(`git add -- ${formatGitArg(f.path)}`)}">Mark resolved</button>
        </span>
      </li>
    `).join('');

    ul.querySelectorAll('[data-cf-act]').forEach((btn) => {
      btn.addEventListener('click', async (e) => {
        e.stopPropagation();
        const act = btn.dataset.cfAct;
        const p = btn.dataset.path;
        if (act === 'open') {
          await openConflictFileDiff(p);
        } else if (act === 'manual') {
          const cfItem = files.find((item) => item.path === p);
          if (cfItem && cfItem.hasMarkers) {
            showConfirm({
              title: `Conflict markers remain in "${p}"`,
              body: 'Conflict markers (<<<<<<<, =======, >>>>>>>) are still present in this file. Are you sure you want to mark it resolved?',
              commands: [`git add -- ${formatGitArg(p)}`],
              confirmLabel: 'Mark Resolved Anyway',
              danger: true,
              onConfirm: () => doResolveConflict(p, 'manual'),
            });
            return;
          }
          await doResolveConflict(p, 'manual');
        } else {
          await doResolveConflict(p, act);
        }
      });
    });
  }

  async function openConflictFileDiff(path) {
    state.conflicts.selectedFile = path;
    $('right-pane').classList.remove('collapsed');
    $('diff-title').textContent = `${path} (conflict markers)`;
    try {
      const view = await api().GetConflictFile(state.repoPath, path);
      const rows = (view.lines || []).map((ln) => {
        let cls = '';
        if (ln.section === 'marker_ours') cls = 'cf-marker-ours';
        else if (ln.section === 'ours') cls = 'cf-ours';
        else if (ln.section === 'marker_sep') cls = 'cf-marker-sep';
        else if (ln.section === 'theirs') cls = 'cf-theirs';
        else if (ln.section === 'marker_theirs') cls = 'cf-marker-theirs';
        return `<tr class="diff-line-row ${cls}"><td class="diff-ln">${ln.lineNum}</td><td>${escapeHtml(ln.content)}</td></tr>`;
      }).join('');
      $('diff-content').innerHTML = `<div class="diff-lines-scroll"><table class="diff-table"><tbody>${rows}</tbody></table></div>`;
    } catch (err) {
      showError('Open Conflict File Failed', err);
    }
  }

  async function syncConflictDiffViewer() {
    const path = state.conflicts.selectedFile;
    if (!path) return;
    const stillConflicted = (state.conflicts.status?.files || []).some((f) => f.path === path);
    if (stillConflicted) {
      await openConflictFileDiff(path);
      return;
    }
    // File is now resolved & staged: show its staged diff in the right pane.
    $('diff-title').textContent = `${path} (resolved · staged)`;
    try {
      const diff = await api().GetFileDiff(state.repoPath, path, true, false);
      renderDiffFiles([diff], 'log');
    } catch (err) {
      clearDiffViewer(`Resolved ${path}.`);
    }
  }

  async function doResolveConflict(path, mode) {
    try {
      const res = await api().ResolveConflict(state.repoPath, path, mode, state.conflicts.savepointId || '');
      if (res.savepoint && res.savepoint.id) state.conflicts.savepointId = res.savepoint.id;
      recordAction(res);
      await refreshAll();
      renderConflicts();
      state.conflicts.selectedFile = path;
      await syncConflictDiffViewer();
    } catch (err) {
      showError('Conflict Resolution Failed', err);
    }
  }

  // Navigation
  async function switchView(view, targetCommitHash = null) {
    if (state.view === 'status' && view !== 'status') {
      state.trackedFilterText = '';
      if ($('tracked-search-input')) $('tracked-search-input').value = '';
    }
    state.view = view;
    document.querySelectorAll('.nav-btn').forEach((b) => b.classList.toggle('active', b.dataset.view === view));
    $('view-status').classList.toggle('hidden', view !== 'status');
    $('view-review').classList.toggle('hidden', view !== 'review');
    $('view-conflicts').classList.toggle('hidden', view !== 'conflicts');
    $('view-log').classList.toggle('hidden', view !== 'log');
    $('view-savepoints').classList.toggle('hidden', view !== 'savepoints');
    $('view-file-history').classList.add('hidden');
    updateRightPaneToolbar();

    if (view === 'status') {
      $('center-title').textContent = 'Working Tree Status';
      await syncSelectedDiff();
    } else if (view === 'review') {
      $('center-title').textContent = 'Review Changes';
      await refreshReview();
    } else if (view === 'conflicts') {
      $('center-title').textContent = 'Conflict Resolver';
      await refreshConflicts();
      renderConflicts();
    } else if (view === 'log') {
      $('center-title').textContent = 'Commit History';
      await refreshLog(false);
      const pickHash = targetCommitHash || (state.commits.length > 0 ? state.commits[0].hash : null);
      if (pickHash) {
        if (!state.commits.some((c) => c.hash === pickHash)) {
          state.selectedCommitHash = pickHash;
        }
        await selectCommit(pickHash);
      } else {
        state.selectedCommitHash = null;
        clearDiffViewer('No commits in this repository yet.');
      }
    } else if (view === 'savepoints') {
      $('center-title').textContent = 'Savepoints';
      clearDiffViewer('Select a file in Status or a commit in Log to view its diff.');
      refreshSavepoints();
    }
  }

  // Resizable splitters
  function setupSplitters() {
    const leftSplitter = $('splitter-left');
    const rightSplitter = $('splitter-right');
    const bottomSplitter = $('splitter-bottom');

    leftSplitter.addEventListener('mousedown', () => {
      const onMove = (e) => {
        const w = Math.max(170, Math.min(420, e.clientX));
        $('left-sidebar').style.width = `${w}px`;
      };
      const onUp = () => {
        window.removeEventListener('mousemove', onMove);
        window.removeEventListener('mouseup', onUp);
      };
      window.addEventListener('mousemove', onMove);
      window.addEventListener('mouseup', onUp);
    });

    rightSplitter.addEventListener('mousedown', () => {
      const onMove = (e) => {
        const w = Math.max(260, Math.min(window.innerWidth - 450, window.innerWidth - e.clientX));
        $('right-pane').style.flex = `0 0 ${w}px`;
      };
      const onUp = () => {
        window.removeEventListener('mousemove', onMove);
        window.removeEventListener('mouseup', onUp);
      };
      window.addEventListener('mousemove', onMove);
      window.addEventListener('mouseup', onUp);
    });

    bottomSplitter.addEventListener('mousedown', () => {
      const onMove = (e) => {
        const h = Math.max(120, Math.min(360, window.innerHeight - e.clientY - 46));
        $('bottom-panel').style.height = `${h}px`;
      };
      const onUp = () => {
        window.removeEventListener('mousemove', onMove);
        window.removeEventListener('mouseup', onUp);
      };
      window.addEventListener('mousemove', onMove);
      window.addEventListener('mouseup', onUp);
    });
  }

  // Keyboard shortcuts
  function setupShortcuts() {
    document.addEventListener('keydown', async (e) => {
      const tag = document.activeElement ? document.activeElement.tagName.toLowerCase() : '';
      const isTyping = tag === 'input' || tag === 'textarea';

      if (e.key === 'F5') {
        e.preventDefault();
        await refreshAll();
        showToast('Refreshed');
        return;
      }

      if (e.ctrlKey && e.key === 'Enter') {
        if (!$('btn-commit').disabled) {
          e.preventDefault();
          doCommit();
        }
        return;
      }

      if (isTyping) return;

      if (e.code === 'Space' && state.view === 'status' && state.selectedFile) {
        e.preventDefault();
        const { path, group } = state.selectedFile;
        if (group === 'staged') await doUnstageFile(path);
        else await doStageFile(path);
      } else if (e.ctrlKey && (e.key === 'z' || e.key === 'Z')) {
        e.preventDefault();
        const idx = state.undoHistory.findIndex((u) => u.undoType && !u.undone);
        if (idx >= 0) await runUndoByIndex(idx);
      }
    });
  }

  function escapeHtml(str) {
    return String(str ?? '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  function escapeAttr(str) {
    return escapeHtml(str).replace(/'/g, '&#39;');
  }

  // ===== Phase 5: GitHub Connect, Publish, Push / Pull / Fetch =====

  function stopDevicePoll() {
    if (state.github.pollTimer) {
      clearTimeout(state.github.pollTimer);
      state.github.pollTimer = null;
    }
  }

  async function refreshGitHubStatus() {
    try {
      const st = await api().GetGitHubStatus();
      state.github.connected = Boolean(st?.connected);
      state.github.expired = Boolean(st?.expired);
      state.github.deviceFlowConfigured = Boolean(st?.deviceFlowConfigured);
      state.github.account = st?.account || null;
      renderGitHubAccount();
    } catch (_) {
      state.github.connected = false;
      state.github.account = null;
      renderGitHubAccount();
    }
  }

  function renderGitHubAccount() {
    const btnConnect = $('btn-gh-connect');
    const wrap = $('gh-account-wrap');
    const menu = $('gh-account-menu');
    if (state.github.connected && state.github.account) {
      btnConnect.classList.add('hidden');
      wrap.classList.remove('hidden');
      $('gh-login').textContent = `@${state.github.account.login}`;
      const avatar = $('gh-avatar');
      if (state.github.account.avatarUrl) {
        avatar.src = state.github.account.avatarUrl;
        avatar.classList.remove('hidden');
      } else {
        avatar.classList.add('hidden');
      }
    } else {
      btnConnect.classList.remove('hidden');
      wrap.classList.add('hidden');
      menu.classList.add('hidden');
    }
  }

  async function refreshRemoteInfo() {
    if (!state.repoPath) {
      state.remoteInfo = null;
      renderRemoteBar();
      return;
    }
    try {
      state.remoteInfo = await api().GetRepoRemoteInfo(state.repoPath);
    } catch (_) {
      state.remoteInfo = null;
    }
    renderRemoteBar();
  }

  function renderRemoteBar() {
    const btnPublish = $('btn-gh-publish');
    const controls = $('gh-remote-controls');
    const badge = $('gh-ab-badge');
    const btnOpen = $('btn-gh-open');
    const btnPush = $('btn-gh-push');
    const info = state.remoteInfo;

    if (!state.repoPath || !info) {
      btnPublish.classList.add('hidden');
      controls.classList.add('hidden');
      return;
    }

    if (!info.hasOrigin) {
      btnPublish.classList.remove('hidden');
      controls.classList.add('hidden');
      return;
    }

    btnPublish.classList.add('hidden');
    controls.classList.remove('hidden');

    if (info.hasUpstream) {
      btnPush.textContent = 'Push';
      btnPush.dataset.cmd = 'git push (SAVEPOINT_GH_TOKEN=••• — authenticated via your connected GitHub account)';
    } else {
      btnPush.textContent = 'Publish branch';
      btnPush.dataset.cmd = 'git push -u origin HEAD (SAVEPOINT_GH_TOKEN=••• — authenticated via your connected GitHub account)';
    }

    if (info.ahead > 0 || info.behind > 0) {
      badge.textContent = `↑${info.ahead} ↓${info.behind}`;
      badge.classList.remove('hidden');
    } else {
      badge.classList.add('hidden');
    }

    if (info.isGitHub && info.githubWebUrl) {
      btnOpen.classList.remove('hidden');
      btnOpen.dataset.cmd = `Preview: open ${info.githubWebUrl}`;
    } else {
      btnOpen.classList.add('hidden');
    }
  }

  function openGitHubConnectModal(isExpired = false) {
    stopDevicePoll();
    $('gh-connect-error').classList.add('hidden');
    $('gh-connect-error').textContent = '';
    $('gh-pat-input').value = '';
    $('gh-connect-expired-note').classList.toggle('hidden', !isExpired && !state.github.expired);
    $('gh-device-section').classList.toggle('hidden', !state.github.deviceFlowConfigured);
    $('gh-device-idle').classList.remove('hidden');
    $('gh-device-active').classList.add('hidden');
    $('gh-connect-modal-overlay').classList.remove('hidden');
  }

  function closeGitHubConnectModal() {
    stopDevicePoll();
    $('gh-pat-input').value = '';
    $('gh-connect-modal-overlay').classList.add('hidden');
  }

  async function startGitHubDeviceFlow() {
    $('gh-connect-error').classList.add('hidden');
    try {
      const res = await api().StartGitHubDeviceFlow();
      state.github.deviceCode = res.deviceCode;
      state.github.userCode = res.userCode;
      state.github.verificationUri = res.verificationUri || 'https://github.com/login/device';
      $('gh-user-code').textContent = res.userCode;
      $('gh-device-status').textContent = 'Waiting for authorization in your browser…';
      $('gh-device-idle').classList.add('hidden');
      $('gh-device-active').classList.remove('hidden');
      scheduleDevicePoll(res.interval || 5);
    } catch (err) {
      $('gh-connect-error').textContent = typeof err === 'string' ? err : (err?.message || String(err));
      $('gh-connect-error').classList.remove('hidden');
    }
  }

  function scheduleDevicePoll(intervalSec) {
    stopDevicePoll();
    state.github.pollTimer = setTimeout(async () => {
      if ($('gh-connect-modal-overlay').classList.contains('hidden')) return;
      try {
        const res = await api().PollGitHubDeviceFlow(state.github.deviceCode);
        if (res.status === 'authorized') {
          state.github.connected = true;
          state.github.expired = false;
          state.github.account = res.account;
          renderGitHubAccount();
          closeGitHubConnectModal();
          showToast(`Connected to GitHub as @${res.account?.login || 'user'}`);
          return;
        }
        if (res.status === 'pending') {
          scheduleDevicePoll(intervalSec);
          return;
        }
        if (res.status === 'slow_down') {
          scheduleDevicePoll(res.interval || intervalSec + 5);
          return;
        }
        $('gh-device-idle').classList.remove('hidden');
        $('gh-device-active').classList.add('hidden');
        $('gh-connect-error').textContent = res.message || `GitHub authorization ${res.status}.`;
        $('gh-connect-error').classList.remove('hidden');
      } catch (err) {
        $('gh-connect-error').textContent = typeof err === 'string' ? err : (err?.message || String(err));
        $('gh-connect-error').classList.remove('hidden');
      }
    }, Math.max(1, intervalSec) * 1000);
  }

  async function connectGitHubWithPAT() {
    const input = $('gh-pat-input');
    const token = input.value.trim();
    if (!token) {
      $('gh-connect-error').textContent = 'Please paste a GitHub Personal Access Token.';
      $('gh-connect-error').classList.remove('hidden');
      return;
    }
    $('gh-connect-error').classList.add('hidden');
    try {
      const account = await api().ConnectGitHubWithPAT(token);
      input.value = '';
      state.github.connected = true;
      state.github.expired = false;
      state.github.account = account;
      renderGitHubAccount();
      closeGitHubConnectModal();
      showToast(`Connected to GitHub as @${account.login}`);
    } catch (err) {
      input.value = '';
      $('gh-connect-error').textContent = typeof err === 'string' ? err : (err?.message || String(err));
      $('gh-connect-error').classList.remove('hidden');
    }
  }

  async function disconnectGitHubAccount() {
    $('gh-account-menu').classList.add('hidden');
    try {
      await api().DisconnectGitHub();
      state.github.connected = false;
      state.github.expired = false;
      state.github.account = null;
      renderGitHubAccount();
      showToast('Disconnected GitHub account');
    } catch (err) {
      showError('Disconnect Failed', err);
    }
  }

  function sanitizeGitHubRepoName(raw) {
    return String(raw || '')
      .trim()
      .replace(/[^A-Za-z0-9._-]+/g, '-')
      .replace(/^-+|-+$/g, '') || 'my-repo';
  }

  function isValidGitHubRepoName(name) {
    return /^[A-Za-z0-9._-]+$/.test(name) && !name.startsWith('.') && !name.endsWith('.');
  }

  function updatePublishPreview() {
    const name = $('gh-pub-name').value.trim() || '<repo-name>';
    const vis = document.querySelector('input[name="gh-pub-vis"]:checked')?.value || 'private';
    const owner = state.github.account?.login || '<your-account>';
    const pushTarget = state.remoteInfo?.isDetached ? 'HEAD:refs/heads/main' : 'HEAD';
    $('gh-pub-preview').textContent = [
      `1. POST https://api.github.com/user/repos (${owner}/${name}, ${vis})`,
      `2. git remote add origin https://github.com/${owner}/${name}.git`,
      `3. git push -u origin ${pushTarget} (SAVEPOINT_GH_TOKEN=••• — authenticated via your connected GitHub account)`,
    ].join('\n');
  }

  async function openPublishModal() {
    if (!state.repoPath) return;
    await refreshRemoteInfo();
    if (!state.github.connected) {
      openGitHubConnectModal(state.github.expired);
      showToast('Connect your GitHub account first to publish.');
      return;
    }
    const defaultName = sanitizeGitHubRepoName(state.repoName || state.repoPath.split(/[\\/]/).pop());
    $('gh-pub-name').value = defaultName;
    $('gh-pub-desc').value = '';
    const privRadio = document.querySelector('input[name="gh-pub-vis"][value="private"]');
    if (privRadio) privRadio.checked = true;
    $('gh-pub-error').classList.add('hidden');
    $('gh-pub-error').textContent = '';
    $('gh-pub-retry').classList.add('hidden');
    $('gh-pub-confirm').classList.remove('hidden');

    const hasCommits = Boolean(state.remoteInfo?.hasCommits);
    $('gh-publish-no-commits').classList.toggle('hidden', hasCommits);
    $('gh-pub-confirm').disabled = !hasCommits;

    updatePublishPreview();
    $('gh-publish-modal-overlay').classList.remove('hidden');
  }

  function closePublishModal() {
    $('gh-publish-modal-overlay').classList.add('hidden');
  }

  async function runPublishToGitHub() {
    const name = $('gh-pub-name').value.trim();
    const desc = $('gh-pub-desc').value.trim();
    const isPrivate = (document.querySelector('input[name="gh-pub-vis"]:checked')?.value || 'private') === 'private';

    if (!isValidGitHubRepoName(name)) {
      $('gh-pub-error').textContent = 'Repository name may only contain letters, numbers, ".", "-", and "_".';
      $('gh-pub-error').classList.remove('hidden');
      return;
    }

    $('gh-pub-error').classList.add('hidden');
    showBusy('Publishing to GitHub…', `Creating ${name} and pushing…`);
    try {
      const res = await api().PublishToGitHub(state.repoPath, name, desc, isPrivate);
      hideBusy();
      if (res.sessionExpired) {
        await refreshGitHubStatus();
        closePublishModal();
        openGitHubConnectModal(true);
        return;
      }
      if (res.remoteAdded && !res.success) {
        await refreshAll();
        $('gh-pub-error').textContent = `Repository created and origin added, but push failed: ${res.action?.message || 'Unknown error'}`;
        $('gh-pub-error').classList.remove('hidden');
        $('gh-pub-confirm').classList.add('hidden');
        $('gh-pub-retry').classList.remove('hidden');
        return;
      }
      closePublishModal();
      if (res.action) recordAction(res.action);
      await refreshAll();
    } catch (err) {
      hideBusy();
      const msg = typeof err === 'string' ? err : (err?.message || String(err));
      if (msg.startsWith('NO_COMMITS:')) {
        $('gh-publish-no-commits').classList.remove('hidden');
        $('gh-pub-confirm').disabled = true;
      } else {
        $('gh-pub-error').textContent = msg;
        $('gh-pub-error').classList.remove('hidden');
      }
    }
  }

  async function runFetchRepo() {
    if (!state.repoPath) return;
    showBusy('Fetching from origin…', 'git fetch origin');
    try {
      const res = await api().FetchRepo(state.repoPath);
      hideBusy();
      if (res.sessionExpired) {
        await refreshGitHubStatus();
        openGitHubConnectModal(true);
        return;
      }
      if (!res.success) {
        showError('Fetch Failed', res.message || 'git fetch origin failed');
        return;
      }
      setCommandPreview(res.command || 'git fetch origin');
      showToast(res.message || 'Fetched from origin');
      await refreshAll();
    } catch (err) {
      hideBusy();
      showError('Fetch Failed', err);
    }
  }

  async function runPullRepo() {
    if (!state.repoPath) return;
    showBusy('Pulling from origin…', 'Creating safety savepoint & running git pull --ff-only…');
    try {
      const res = await api().PullRepo(state.repoPath);
      hideBusy();
      if (res.sessionExpired) {
        await refreshGitHubStatus();
        openGitHubConnectModal(true);
        return;
      }
      if (res.hasConflicts) {
        recordAction(res);
        await refreshAll();
        showToast('Pull created conflicts — resolve them in Conflict Resolver.');
        return;
      }
      if (res.diverged) {
        showConfirm({
          title: 'Branch Diverged from Origin',
          body: `Your local branch and ${res.originBranch || 'origin'} have diverged, so a fast-forward pull could not complete. A safety savepoint was created.`,
          commands: [res.command || 'git pull --ff-only', `git reset --soft ${res.originBranch || 'origin/main'}`],
          confirmLabel: `Reset to ${res.originBranch || 'origin'}…`,
          danger: true,
          onConfirm: () => {
            if (res.originBranch) openResetModal(res.originBranch);
          },
        });
        await refreshAll();
        return;
      }
      if (!res.success) {
        showError('Pull Failed', res.message || 'git pull --ff-only failed');
        return;
      }
      recordAction(res);
      await refreshAll();
    } catch (err) {
      hideBusy();
      showError('Pull Failed', err);
    }
  }

  async function runPushRepo() {
    if (!state.repoPath) return;
    showBusy('Pushing to origin…', 'git push');
    try {
      const res = await api().PushRepo(state.repoPath);
      hideBusy();
      if (res.sessionExpired) {
        await refreshGitHubStatus();
        openGitHubConnectModal(true);
        return;
      }
      if (res.needsPull) {
        showConfirm({
          title: 'Remote Has Newer Commits',
          body: 'Push was rejected because the remote branch has commits you do not have locally. Pull first?',
          commands: [res.command || 'git push', 'git pull --ff-only'],
          confirmLabel: 'Pull',
          danger: false,
          onConfirm: () => runPullRepo(),
        });
        return;
      }
      if (!res.success) {
        showError('Push Failed', res.message || 'git push failed');
        return;
      }
      recordAction(res);
      await refreshAll();
      return true;
    } catch (err) {
      hideBusy();
      showError('Push Failed', err);
      return false;
    }
  }

  // Wire up events
  window.addEventListener('DOMContentLoaded', async () => {
    setupSplitters();
    setupShortcuts();

    $('btn-download-git').addEventListener('click', () => api().OpenExternalURL('https://git-scm.com/downloads'));
    $('btn-recheck-git').addEventListener('click', checkGit);

    $('btn-open-repo').addEventListener('click', openRepoDialog);
    $('btn-open-repo-empty').addEventListener('click', openRepoDialog);
    $('btn-refresh').addEventListener('click', refreshAll);
    $('btn-toggle-diff').addEventListener('click', () => $('right-pane').classList.toggle('collapsed'));
    $('btn-close-diff').addEventListener('click', () => $('right-pane').classList.add('collapsed'));

    document.querySelectorAll('.nav-btn').forEach((btn) => {
      btn.addEventListener('click', () => switchView(btn.dataset.view));
    });

    $('btn-stage-all').addEventListener('click', async () => {
      if (!state.repoPath) return;
      try {
        const res = await api().StageAll(state.repoPath);
        recordAction(res);
        await refreshStatus();
        await syncSelectedDiff();
      } catch (err) { showError('Stage All Failed', err); }
    });

    $('btn-unstage-all').addEventListener('click', async () => {
      if (!state.repoPath) return;
      try {
        const res = await api().UnstageAll(state.repoPath);
        recordAction(res);
        await refreshAll();
        await syncSelectedDiff();
      } catch (err) { showError('Unstage All Failed', err); }
    });

    $('commit-message').addEventListener('input', updateCommitButtonState);
    $('btn-commit').addEventListener('click', doCommit);
    $('btn-amend').addEventListener('click', doAmend);

    $('btn-fix-identity').addEventListener('click', openIdentityDialog);
    $('input-gh-id').addEventListener('input', updateIdentityCmdPreview);
    $('input-gh-user').addEventListener('input', updateIdentityCmdPreview);
    $('identity-cancel').addEventListener('click', () => $('identity-modal-overlay').classList.add('hidden'));
    $('identity-save').addEventListener('click', async () => {
      const user = $('input-gh-user').value.trim();
      const ghId = $('input-gh-id').value.trim();
      try {
        const res = await api().SetNoreplyIdentity(state.repoPath, user, ghId);
        $('identity-modal-overlay').classList.add('hidden');
        recordAction(res);
        await refreshIdentity();
      } catch (err) {
        showError('Identity Update Failed', err);
      }
    });

    function updateNewBranchCmdPreview() {
      const val = $('input-new-branch').value.trim();
      const cmd = val
        ? `git switch -c ${formatGitArg(val)}`
        : 'Preview: enter a branch name to run git switch -c';
      $('btn-create-branch-confirm').dataset.cmd = cmd;
      $('input-new-branch').dataset.cmd = cmd;
      setCommandPreview(cmd);
    }

    function dismissNewBranchInput() {
      $('input-new-branch').value = '';
      $('new-branch-row').classList.add('hidden');
      setCommandPreview('git status --porcelain=v2 --branch');
    }

    $('btn-new-branch').addEventListener('click', () => {
      const row = $('new-branch-row');
      row.classList.toggle('hidden');
      if (row.classList.contains('hidden')) {
        dismissNewBranchInput();
      } else {
        updateNewBranchCmdPreview();
        $('input-new-branch').focus();
      }
    });
    $('input-new-branch').addEventListener('input', updateNewBranchCmdPreview);
    $('btn-create-branch-confirm').addEventListener('click', doCreateBranch);
    $('btn-cancel-branch').addEventListener('click', dismissNewBranchInput);
    $('input-new-branch').addEventListener('keydown', (e) => {
      if (e.key === 'Enter') doCreateBranch();
      else if (e.key === 'Escape') dismissNewBranchInput();
    });

    $('btn-create-savepoint-top').addEventListener('click', async () => {
      const label = $('header-sp-label').value.trim();
      await doCreateSavepoint(label);
      $('header-sp-label').value = '';
    });
    $('btn-create-sp').addEventListener('click', () => doCreateSavepoint($('input-sp-label').value.trim()));
    $('btn-cleanup-expired').addEventListener('click', async () => {
      if (!state.repoPath) return;
      try {
        const res = await api().CleanupExpiredSavepoints(state.repoPath);
        recordAction(res);
        await refreshSavepoints();
      } catch (err) {
        showError('Cleanup Failed', err);
      }
    });

    $('btn-reset-soft').addEventListener('click', () => executeReset('soft'));
    $('btn-reset-mixed').addEventListener('click', () => executeReset('mixed'));
    $('btn-reset-hard').addEventListener('click', () => executeReset('hard'));
    $('reset-modal-cancel').addEventListener('click', () => {
      $('reset-modal-overlay').classList.add('hidden');
      state.resetTargetHash = null;
    });

    $('guard-override-checkbox').addEventListener('change', (e) => {
      $('guard-proceed').disabled = !e.target.checked;
    });
    $('guard-cancel').addEventListener('click', () => {
      $('guard-modal-overlay').classList.add('hidden');
      state.guardPendingFn = null;
    });
    $('guard-proceed').addEventListener('click', async () => {
      const fn = state.guardPendingFn;
      $('guard-modal-overlay').classList.add('hidden');
      state.guardPendingFn = null;
      if (fn) await fn();
    });

    $('modal-cancel').addEventListener('click', closeConfirm);
    $('modal-alt').addEventListener('click', async () => {
      const fn = state.modalAltFn;
      closeConfirm();
      if (fn) await fn();
    });
    $('modal-confirm').addEventListener('click', async () => {
      const fn = state.modalConfirmFn;
      closeConfirm();
      if (fn) await fn();
    });
    $('error-close').addEventListener('click', () => $('error-overlay').classList.add('hidden'));

    // Auto-refresh on window focus
    window.addEventListener('focus', () => {
      if (state.repoPath) refreshAll();
    });

    if (window.runtime && window.runtime.EventsOn) {
      window.runtime.EventsOn('busy-step', (step) => updateBusyStep(step));
    }

    $('btn-view-diff').addEventListener('click', () => {
      if (state.view === 'log' && state.selectedCommitFile) {
        const { hash, path, isMerge } = state.selectedCommitFile;
        openCommitFileView(hash, path, isMerge);
      } else if (state.selectedFile) {
        selectFile(state.selectedFile.path, state.selectedFile.group);
      }
    });
    $('btn-view-blame').addEventListener('click', () => {
      if (state.view === 'log' && state.selectedCommitFile) {
        openBlameForFile(state.selectedCommitFile.path, state.selectedCommitFile.hash);
      } else if (state.selectedFile && state.selectedFile.group !== 'untracked') {
        openBlameForFile(state.selectedFile.path, '');
      }
    });
    $('btn-view-file-history').addEventListener('click', () => {
      if (state.view === 'log' && state.selectedCommitFile) {
        openFileHistory(state.selectedCommitFile.path);
      } else if (state.selectedFile && state.selectedFile.group !== 'untracked') {
        openFileHistory(state.selectedFile.path);
      }
    });
    $('btn-view-file-at-commit').addEventListener('click', () => {
      if (state.selectedCommitFile) {
        viewFileAtCommit(state.selectedCommitFile.hash, state.selectedCommitFile.path);
      }
    });
    $('btn-fh-back').addEventListener('click', () => switchView('status'));

    $('btn-toggle-tracked').addEventListener('click', async () => {
      state.trackedExpanded = !state.trackedExpanded;
      $('btn-toggle-tracked').innerHTML = `${state.trackedExpanded ? '▾' : '▸'} All tracked files <span id="count-tracked" class="badge">${state.trackedFiles.length}</span>`;
      $('tracked-files-body').classList.toggle('hidden', !state.trackedExpanded);
      if (state.trackedExpanded) {
        await refreshTrackedFiles();
        renderTrackedFiles();
      }
    });
    $('tracked-search-input').addEventListener('input', (e) => {
      state.trackedFilterText = e.target.value;
      renderTrackedFiles();
    });

    $('log-search-input').addEventListener('input', (e) => {
      state.logFilterText = e.target.value;
      updateSearchAllCmdPreview();
      renderLog();
    });
    $('log-author-select').addEventListener('change', (e) => {
      state.logFilterAuthor = e.target.value;
      updateSearchAllCmdPreview();
      renderLog();
    });
    $('btn-log-clear').addEventListener('click', async () => {
      $('log-search-input').value = '';
      $('log-author-select').value = '';
      state.logFilterText = '';
      state.logFilterAuthor = '';
      updateSearchAllCmdPreview();
      if (state.logSearchAllMode) {
        await refreshLog(false);
      } else {
        renderLog();
      }
    });
    $('btn-log-search-all').addEventListener('click', runSearchAllHistory);
    $('btn-log-load-more').addEventListener('click', () => refreshLog(true));

    $('btn-quick-review-status').addEventListener('click', quickReviewChanges);
    $('btn-quick-review-sp').addEventListener('click', quickReviewChanges);
    $('review-baseline-select').addEventListener('change', async (e) => {
      state.review.baselineKey = e.target.value;
      state.review.selectedFile = null;
      await refreshReview();
    });
    $('btn-review-keep-all').addEventListener('click', confirmKeepAllReview);
    $('btn-review-revert-all').addEventListener('click', confirmRevertAllReview);
    $('btn-review-create-sp').addEventListener('click', () => doCreateSavepoint(''));
    $('btn-drop-stash').addEventListener('click', async () => {
      try {
        const res = await api().DropRetainedStash(state.repoPath, state.conflicts.retainedStash || 'stash@{0}');
        state.conflicts.retainedStash = '';
        recordAction(res);
        await refreshConflicts();
        renderConflicts();
      } catch (err) {
        showError('Drop Stash Failed', err);
      }
    });

    $('btn-about').addEventListener('click', () => $('about-modal-overlay').classList.remove('hidden'));
    $('about-close').addEventListener('click', () => $('about-modal-overlay').classList.add('hidden'));
    $('btn-about-git').addEventListener('click', () => api().OpenExternalURL('https://git-scm.com'));
    $('btn-about-repo').addEventListener('click', () => api().OpenExternalURL('https://github.com/F0rS3c/Savepoint'));

    // Phase 5: GitHub & Remote events
    $('btn-gh-connect').addEventListener('click', () => openGitHubConnectModal(false));
    $('gh-connect-close').addEventListener('click', closeGitHubConnectModal);
    $('btn-gh-device-start').addEventListener('click', startGitHubDeviceFlow);
    $('btn-gh-copy-code').addEventListener('click', async () => {
      if (state.github.userCode && navigator.clipboard) {
        await navigator.clipboard.writeText(state.github.userCode);
        showToast('Device code copied');
      }
    });
    $('btn-gh-open-device').addEventListener('click', () => api().OpenExternalURL(state.github.verificationUri || 'https://github.com/login/device'));
    $('btn-gh-pat-connect').addEventListener('click', connectGitHubWithPAT);
    $('btn-gh-pat-help').addEventListener('click', () => api().OpenExternalURL('https://github.com/settings/tokens'));
    $('gh-account-chip').addEventListener('click', (e) => {
      e.stopPropagation();
      $('gh-account-menu').classList.toggle('hidden');
    });
    document.addEventListener('click', () => $('gh-account-menu').classList.add('hidden'));
    $('btn-gh-profile').addEventListener('click', () => {
      $('gh-account-menu').classList.add('hidden');
      if (state.github.account?.htmlUrl) api().OpenExternalURL(state.github.account.htmlUrl);
    });
    $('btn-gh-disconnect').addEventListener('click', disconnectGitHubAccount);

    $('btn-gh-publish').addEventListener('click', openPublishModal);
    $('gh-pub-cancel').addEventListener('click', closePublishModal);
    $('gh-pub-name').addEventListener('input', updatePublishPreview);
    document.querySelectorAll('input[name="gh-pub-vis"]').forEach((r) => r.addEventListener('change', updatePublishPreview));
    $('btn-gh-go-commit').addEventListener('click', () => {
      closePublishModal();
      switchView('status');
      $('commit-summary')?.focus();
    });
    $('gh-pub-confirm').addEventListener('click', runPublishToGitHub);
    $('gh-pub-retry').addEventListener('click', async () => {
      const ok = await runPushRepo();
      if (ok) closePublishModal();
    });

    $('btn-gh-fetch').addEventListener('click', runFetchRepo);
    $('btn-gh-pull').addEventListener('click', runPullRepo);
    $('btn-gh-push').addEventListener('click', runPushRepo);
    $('btn-gh-open').addEventListener('click', () => {
      if (state.remoteInfo?.githubWebUrl) api().OpenExternalURL(state.remoteInfo.githubWebUrl);
    });

    await loadAppInfo();
    await refreshGitHubStatus();
    const ok = await checkGit();
    if (ok) {
      await loadRecents();
    }
    updateCommitButtonState();
  });
})();
