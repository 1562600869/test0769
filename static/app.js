let currentUser = null;

function init() {
    const savedUser = localStorage.getItem('currentUser');
    if (savedUser) {
        currentUser = JSON.parse(savedUser);
        updateUserDisplay();
    }
    loadMembers();
    if (window.location.pathname === '/' || window.location.pathname === '/index.html') {
        loadProblems();
    }
}

function updateUserDisplay() {
    const el = document.getElementById('current-user');
    if (currentUser) {
        el.textContent = `👤 ${currentUser.nickname}`;
    } else {
        el.textContent = '请先注册/登录';
    }
}

async function register() {
    const nickname = document.getElementById('nickname-input').value.trim();
    if (!nickname) {
        alert('请输入昵称');
        return;
    }

    try {
        const response = await fetch('/api/members', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ nickname })
        });

        if (response.status === 409) {
            const members = await fetch('/api/members').then(r => r.json());
            const existing = members.find(m => m.nickname === nickname);
            if (existing) {
                currentUser = existing;
                localStorage.setItem('currentUser', JSON.stringify(currentUser));
                updateUserDisplay();
                alert(`欢迎回来，${nickname}！`);
                loadMembers();
                return;
            }
        }

        if (!response.ok) {
            const data = await response.json();
            alert(data.error || '注册失败');
            return;
        }

        const member = await response.json();
        currentUser = member;
        localStorage.setItem('currentUser', JSON.stringify(currentUser));
        updateUserDisplay();
        alert(`注册成功，欢迎 ${nickname}！`);
        loadMembers();
    } catch (e) {
        alert('请求失败：' + e.message);
    }
}

async function loadMembers() {
    try {
        const members = await fetch('/api/members').then(r => r.json());
        const container = document.getElementById('members-list');
        if (!container) return;
        
        container.innerHTML = members.map(m => `
            <div class="member-item" onclick="goToProfile(${m.id})">
                <div class="member-avatar">${m.nickname.charAt(0).toUpperCase()}</div>
                <span>${m.nickname}</span>
            </div>
        `).join('');
    } catch (e) {
        console.error('加载成员失败', e);
    }
}

function goToProfile(memberId) {
    window.location.href = `/profile.html?id=${memberId}`;
}

async function loadProblems() {
    try {
        const problems = await fetch('/api/problems').then(r => r.json());
        const container = document.getElementById('problems-list');
        if (!container) return;

        if (problems.length === 0) {
            container.innerHTML = '<p style="color:#666;text-align:center;padding:2rem;">暂无题目，快来发布第一个吧！</p>';
            return;
        }

        container.innerHTML = problems.map(p => `
            <div class="problem-item" onclick="goToProblem(${p.id})">
                <h4>${escapeHtml(p.title)}</h4>
                <div class="problem-meta">
                    <span class="difficulty difficulty-${p.difficulty}">${p.difficulty}</span>
                    <span>👤 ${escapeHtml(p.author_name)}</span>
                    <span>📅 ${formatDate(p.created_at)}</span>
                </div>
                ${p.tags ? `<div class="tags">${p.tags.split(',').map(t => `<span class="tag">${escapeHtml(t.trim())}</span>`).join('')}</div>` : ''}
            </div>
        `).join('');
    } catch (e) {
        console.error('加载题目失败', e);
    }
}

function goToProblem(problemId) {
    window.location.href = `/problem.html?id=${problemId}`;
}

function showCreateProblemModal() {
    if (!currentUser) {
        alert('请先注册/登录');
        return;
    }
    document.getElementById('create-problem-modal').style.display = 'block';
}

function closeModal(modalId) {
    document.getElementById(modalId).style.display = 'none';
}

async function createProblem() {
    if (!currentUser) {
        alert('请先登录');
        return;
    }

    const title = document.getElementById('problem-title').value.trim();
    const description = document.getElementById('problem-description').value.trim();
    const difficulty = document.getElementById('problem-difficulty').value;
    const tags = document.getElementById('problem-tags').value.trim();

    if (!title || !description) {
        alert('请填写标题和描述');
        return;
    }

    try {
        const response = await fetch('/api/problems', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                title,
                description,
                difficulty,
                tags,
                author_id: currentUser.id
            })
        });

        if (!response.ok) {
            const data = await response.json();
            alert(data.error || '发布失败');
            return;
        }

        alert('发布成功！');
        closeModal('create-problem-modal');
        document.getElementById('problem-title').value = '';
        document.getElementById('problem-description').value = '';
        document.getElementById('problem-tags').value = '';
        loadProblems();
    } catch (e) {
        alert('请求失败：' + e.message);
    }
}

async function loadProblemDetail() {
    const params = new URLSearchParams(window.location.search);
    const problemId = params.get('id');
    if (!problemId) {
        window.location.href = '/';
        return;
    }

    try {
        const url = currentUser 
            ? `/api/problems/${problemId}?voter_nickname=${encodeURIComponent(currentUser.nickname)}`
            : `/api/problems/${problemId}`;
        const data = await fetch(url).then(r => r.json());
        
        renderProblemDetail(data.problem);
        renderSolutions(data.solutions);
    } catch (e) {
        console.error('加载题目详情失败', e);
    }
}

function renderProblemDetail(problem) {
    const container = document.getElementById('problem-detail');
    container.innerHTML = `
        <h2>${escapeHtml(problem.title)}</h2>
        <div class="problem-meta" style="margin-bottom:1rem;">
            <span class="difficulty difficulty-${problem.difficulty}">${problem.difficulty}</span>
            <span>👤 <a href="/profile.html?id=${problem.author_id}" style="color:#667eea;text-decoration:none;">${escapeHtml(problem.author_name)}</a></span>
            <span>📅 ${formatDate(problem.created_at)}</span>
        </div>
        ${problem.tags ? `<div class="tags">${problem.tags.split(',').map(t => `<span class="tag">${escapeHtml(t.trim())}</span>`).join('')}</div>` : ''}
        <div style="margin-top:1rem;line-height:1.8;color:#444;white-space:pre-wrap;">${escapeHtml(problem.description)}</div>
    `;
}

function renderSolutions(solutions) {
    const container = document.getElementById('solutions-list');
    
    if (solutions.length === 0) {
        container.innerHTML = '<p style="color:#666;text-align:center;padding:2rem;">暂无解法，快来提交第一个吧！</p>';
        return;
    }

    container.innerHTML = solutions.map((s, index) => `
        <div class="solution-item" style="border-left: 4px solid ${index === 0 ? '#667eea' : '#eee'};">
            <div class="solution-header">
                <div>
                    <span class="solution-author">
                        <a href="/profile.html?id=${s.author_id}" style="color:#667eea;text-decoration:none;">${escapeHtml(s.author_name)}</a>
                    </span>
                    ${index === 0 ? ' 🏆 最佳解法' : ''}
                </div>
                <span class="solution-language">${escapeHtml(s.language)}</span>
            </div>
            <div class="solution-description">${escapeHtml(s.description)}</div>
            <div class="solution-code">${escapeHtml(s.code_snippet)}</div>
            <div class="vote-section">
                <span class="vote-count">👍 ${s.votes}</span>
                ${renderVoteButton(s)}
            </div>
        </div>
    `).join('');
}

function renderVoteButton(solution) {
    if (!currentUser) {
        return '<span style="color:#999;font-size:0.875rem;">登录后可投票</span>';
    }

    if (solution.author_name === currentUser.nickname) {
        return '<span style="color:#999;font-size:0.875rem;">不能给自己投票</span>';
    }

    if (solution.voted_solution && solution.voted_solution !== solution.id) {
        return '<span style="color:#999;font-size:0.875rem;">已投票给其他解法</span>';
    }

    if (solution.has_voted) {
        return `<button class="vote-btn voted" disabled>✓ 已投票</button>`;
    }

    return `<button class="vote-btn" onclick="vote(${solution.id})">投票</button>`;
}

async function submitSolution() {
    if (!currentUser) {
        alert('请先登录');
        return;
    }

    const params = new URLSearchParams(window.location.search);
    const problemId = params.get('id');

    const description = document.getElementById('solution-description').value.trim();
    const language = document.getElementById('solution-language').value;
    const code = document.getElementById('solution-code').value.trim();

    if (!description || !code) {
        alert('请填写解法描述和代码');
        return;
    }

    try {
        const response = await fetch('/api/solutions', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                problem_id: parseInt(problemId),
                author_id: currentUser.id,
                description,
                language,
                code_snippet: code
            })
        });

        if (!response.ok) {
            const data = await response.json();
            alert(data.error || '提交失败');
            return;
        }

        alert('提交成功！');
        document.getElementById('solution-description').value = '';
        document.getElementById('solution-code').value = '';
        loadProblemDetail();
    } catch (e) {
        alert('请求失败：' + e.message);
    }
}

async function vote(solutionId) {
    if (!currentUser) {
        alert('请先登录');
        return;
    }

    try {
        const response = await fetch('/api/vote', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                solution_id: solutionId,
                voter_nickname: currentUser.nickname
            })
        });

        if (!response.ok) {
            const data = await response.json();
            alert(data.error || '投票失败');
            return;
        }

        loadProblemDetail();
    } catch (e) {
        alert('请求失败：' + e.message);
    }
}

async function loadProfile() {
    const params = new URLSearchParams(window.location.search);
    const memberId = params.get('id');
    if (!memberId) {
        window.location.href = '/';
        return;
    }

    try {
        const data = await fetch(`/api/members/${memberId}`).then(r => r.json());
        renderProfile(data);
    } catch (e) {
        console.error('加载个人主页失败', e);
    }
}

function renderProfile(profile) {
    const container = document.getElementById('profile-detail');
    const { member, problems_count, solutions_count, problems } = profile;

    container.innerHTML = `
        <div class="profile-header">
            <div class="profile-avatar">${member.nickname.charAt(0).toUpperCase()}</div>
            <h2>${escapeHtml(member.nickname)}</h2>
            <p style="color:#666;margin-top:0.5rem;">加入于 ${formatDate(member.created_at)}</p>
            <div class="profile-stats">
                <div class="stat">
                    <div class="stat-value">${problems_count}</div>
                    <div class="stat-label">发布题目</div>
                </div>
                <div class="stat">
                    <div class="stat-value">${solutions_count}</div>
                    <div class="stat-label">提交解法</div>
                </div>
            </div>
        </div>
    `;

    if (problems.length > 0) {
        container.innerHTML += `
            <h3 style="margin-top:2rem;margin-bottom:1rem;">📝 发布的题目</h3>
            ${problems.map(p => `
                <div class="problem-item" onclick="window.location.href='/problem.html?id=${p.id}'" style="margin-bottom:0.5rem;">
                    <h4>${escapeHtml(p.title)}</h4>
                    <div class="problem-meta">
                        <span class="difficulty difficulty-${p.difficulty}">${p.difficulty}</span>
                        <span>📅 ${formatDate(p.created_at)}</span>
                    </div>
                </div>
            `).join('')}
        `;
    }
}

function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
}

function formatDate(dateStr) {
    const date = new Date(dateStr);
    return date.toLocaleDateString('zh-CN', {
        year: 'numeric',
        month: '2-digit',
        day: '2-digit'
    });
}

window.onclick = function(event) {
    const modals = document.getElementsByClassName('modal');
    for (let modal of modals) {
        if (event.target === modal) {
            modal.style.display = 'none';
        }
    }
};

init();
