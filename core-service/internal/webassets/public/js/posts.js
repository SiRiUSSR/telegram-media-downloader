function element(tag, text) {
    const node = document.createElement(tag);
    if (text !== undefined) node.textContent = text;
    return node;
}

async function request(path, options) {
    const response = await fetch(path, options);
    if (!response.ok) throw new Error('Ошибка чтения архива (' + response.status + ')');
    return response.json();
}

export function openPosts(channel, message, download) {
    const dialog = element('dialog');
    dialog.style.cssText = 'width:min(48rem,94vw);max-height:86vh;overflow:auto;margin:auto;padding:1.5rem;border-radius:1rem;color:inherit;background:var(--tg-bg,#253245)';
    const heading = element('h2','Посты');
    const body = element('section');
    const feedback = element('p');
    feedback.setAttribute('role','status');
    function action(label, callback) {
        const button = element('button',label);
        button.type = 'button';
        button.className = 'p-2 rounded hover:bg-tg-hover';
        button.onclick = () => Promise.resolve().then(callback).catch(e => {feedback.textContent=e.message;});
        return button;
    }
    const close = action('Закрыть', () => dialog.close());
    dialog.append(close,heading,feedback,body);
    dialog.addEventListener('close', () => dialog.remove(),{once:true});
    document.body.append(dialog);
    dialog.showModal();

    let sequence = 0;
    async function detail(id, version) {
        const token=++sequence;
        const data=await request('/api/posts/'+id+(version?'?version='+version:''));
        if(token!==sequence)return;
        heading.textContent='Пост № '+id;
        body.replaceChildren(action('← Посты канала',()=>list()));
        const labels=element('label','История ');
        const versions=element('select');
        for(const v of data.versions){
            const option=element('option',(v.Current?'Текущая · ':'')+new Date(v.Date*1000).toLocaleString()+' · № '+v.ID);
            option.value=v.ID; option.selected=v.ID===data.selected;versions.append(option);
        }
        versions.onchange=()=>detail(id,versions.value).catch(e=>{feedback.textContent=e.message;});
        labels.append(versions);body.append(labels);
        for(const i of data.items){
            if(i.Caption){const p=element('p',i.Caption);p.style.whiteSpace='pre-wrap';p.className='my-4';body.append(p);}
            if(!i.Kind)continue;
            if(!i.Hash){body.append(element('p','Файл ожидает загрузки'));continue;}
            const media=element(i.Kind==='video'?'video':'img');
            if(i.Kind==='video'){media.controls=true;media.preload='metadata';}else{media.alt='Фото из публикации';media.loading='lazy';}
            media.style.cssText='display:block;max-width:100%;margin:1rem auto;max-height:60vh';
            media.src='/api/post-files/'+i.Hash;body.append(media);
        }
    }
    async function list(before, lookup) {
        const token=++sequence;
        const q=new URLSearchParams({channel});
        if(before)q.set('before',before);
        if(lookup){if(message)q.set('message',message);else q.set('download',download);}
        const rows=await request('/api/posts?'+q);
        if(token!==sequence)return;
        if(lookup && rows.length)return detail(rows[0].ID);
        heading.textContent='Посты канала';
        body.replaceChildren();
        const label=element('label',' Сохранять историю во всех каналах');
        const check=element('input');check.type='checkbox';check.checked=await request('/api/post-history');
        check.onchange=async()=>{check.disabled=true;try{await request('/api/post-history',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify(check.checked)});}catch(e){check.checked=!check.checked;feedback.textContent=e.message;}finally{check.disabled=false;}};
        label.prepend(check);body.append(label);
        if(!rows.length)body.append(element('p',lookup?'Исходный пост ещё не сохранён':'Постов пока нет'));
        for(const row of rows){
            const count=row.Photos||row.Videos?'Фото: '+row.Photos+' · Видео: '+row.Videos:'Только текст';
            const button=action((row.Caption||'Пост № '+row.ID)+' · '+count,()=>detail(row.ID));
            button.style.display='block';body.append(button);
        }
        if(rows.length===50)body.append(action('Следующие посты',()=>list(rows.at(-1).ID)));
        if(before || lookup)body.append(action('К началу списка',()=>list()));
    }
    list(null,message || download).catch(e=>{feedback.textContent=e.message;});
}
