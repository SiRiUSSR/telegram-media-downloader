import { navigate } from "./router.js";
import { getGroupName } from "./store.js";
const node = (tag, cls, text) => {
    const e = document.createElement(tag);
    e.className = cls || "";
    if (text !== undefined) e.textContent = text;
    return e;
};
async function request(url, options) {
    const r = await fetch(url, options);
    if (!r.ok) throw Error("Ошибка архива · " + r.status);
    return r.json();
}
function button(text, fn) {
    const b = node("button", "posts-button", text);
    b.type = "button";
    b.onclick = fn;
    return b;
}
function media(kind, hash, preview) {
    const e = node(
        kind === "video" ? "video" : "img",
        preview ? "posts-cover" : "posts-media",
    );
    e.src = "/api/post-files/" + hash;
    if (kind === "video") {
        e.controls = !preview;
        e.preload = "metadata";
    } else {
        e.alt = "Фото публикации";
        e.loading = "lazy";
    }
    return e;
}
export function ensurePostsPage() {
    let e = document.getElementById("page-posts");
    if (!e) {
        e = node("div", "posts-page hidden");
        e.id = "page-posts";
        document.getElementById("content-area").append(e);
    }
    return e;
}
export function openPosts(channel, message, download) {
    const q = new URLSearchParams();
    if (message) q.set("message", message);
    else if (download) q.set("download", download);
    navigate("/posts/" + encodeURIComponent(channel) + (q.size ? "?" + q : ""));
}
let generation = 0;
function renderPostGallery(gallery, items) {
    if (!items.length) {
        gallery.append(node("p", "posts-empty", "Текстовая публикация"));
        return;
    }
    const stage = node("figure", "posts-figure posts-stage");
    const strip = node("div", "posts-thumbnails");
    strip.setAttribute("aria-label", "Вложения публикации");
    const counter = node("p", "posts-muted");
    let current = 0;
    function select(index) {
        stage.querySelectorAll("video").forEach(v => v.pause());
        current = index;
        const item = items[index];
        stage.replaceChildren();
        if (item.Hash) {
            const full = media(item.Kind, item.Hash, false);
            if (item.Kind === "photo") {
                const enlarge = button("", () => openPostLightbox(items, current));
                enlarge.className = "posts-enlarge";
                enlarge.setAttribute("aria-label", "Увеличить фото");
                enlarge.append(full);
                stage.append(enlarge);
            } else {
                stage.append(full);
                stage.append(button("Развернуть видео", () => openPostLightbox(items, current)));
            }
        } else {
            stage.append(node("p", "posts-empty", "Файл ожидает загрузки"));
        }
        [...strip.children].forEach((thumb, i) => thumb.setAttribute("aria-pressed", String(i === index)));
        counter.textContent = (index + 1) + " / " + items.length;
    }
    items.forEach((item, index) => {
        const thumb = button("", () => select(index));
        thumb.className = "posts-thumbnail";
        thumb.setAttribute("aria-label", (item.Kind === "video" ? "Видео " : "Фото ") + (index + 1));
        thumb.append(item.Hash ? media(item.Kind, item.Hash, true) : node("span", "", "…"));
        if (item.Kind === "video") thumb.append(node("span", "posts-video-label", "▶"));
        strip.append(thumb);
    });
    gallery.append(stage, strip, counter);
    select(0);
}

function openPostLightbox(items, start) {
    const available = items.filter(item => item.Hash);
    let index = Math.max(0, available.indexOf(items[start]));
    if (!available.length) return;
    const dialog = node("dialog", "posts-lightbox");
    const toolbar = node("div", "posts-lightbox-toolbar");
    const canvas = node("div", "posts-lightbox-canvas");
    const status = node("span", "");
    let scale = 1;
    function zoom(delta) {
        const image = canvas.querySelector("img");
        if (!image) return;
        scale = Math.min(4, Math.max(1, scale + delta));
        image.style.transform = "scale(" + scale + ")";
    }
    function show(next) {
        canvas.querySelectorAll("video").forEach(video => video.pause());
        index = (next + available.length) % available.length;
        scale = 1;
        const item = available[index];
        const content = media(item.Kind, item.Hash, false);
        if (item.Kind === "photo") content.ondblclick = () => zoom(scale === 1 ? 1 : -3);
        canvas.replaceChildren(content);
        canvas.scrollTo(0, 0);
        status.textContent = (index + 1) + " / " + available.length;
    }
    toolbar.append(
        button("←", () => show(index - 1)),
        status,
        button("→", () => show(index + 1)),
        button("−", () => zoom(-0.5)),
        button("+", () => zoom(0.5)),
        button("Закрыть", () => dialog.close()),
    );
    toolbar.children[0].setAttribute("aria-label", "Предыдущее вложение");
    toolbar.children[2].setAttribute("aria-label", "Следующее вложение");
    dialog.setAttribute("aria-label", "Просмотр вложений публикации");
    dialog.append(toolbar, canvas);
    dialog.addEventListener("keydown", event => {
        if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
            event.preventDefault();
            show(index + (event.key === "ArrowRight" ? 1 : -1));
        }
    });
    dialog.addEventListener("close", () => {
        canvas.querySelectorAll("video").forEach(video => video.pause());
        dialog.remove();
    }, {once: true});
    document.body.append(dialog);
    dialog.showModal();
    show(index);
}

export async function decoratePostTiles(tiles, files) {
    const local = Array.from(tiles).filter(
        (t) => t.dataset.id && !t.dataset.peerId,
    );
    try {
        for (let start = 0; start < local.length; start += 500) {
            const batch = local.slice(start, start + 500),
                links = await request(
                    "/api/post-links?ids=" +
                        batch.map((t) => t.dataset.id).join(","),
                );
            for (const tile of batch) {
                const post = links[tile.dataset.id],
                    file = files[Number(tile.dataset.index)];
                if (
                    !post ||
                    !tile.isConnected ||
                    !file ||
                    tile.querySelector(".post-tile-link")
                )
                    continue;
                const a = node("a", "post-tile-link", "▤ Пост");
                a.href =
                    "#/posts/" +
                    encodeURIComponent(file.groupId || file.group_id) +
                    "/" +
                    post;
                a.title = "Открыть публикацию";
                a.onclick = (e) => e.stopPropagation();
                tile.append(a);
            }
        }
    } catch (e) {
        console.warn("post links", e);
    }
}
export async function renderPosts(channel, id, query = {}) {
    query={...query,order:query.order||localStorage.getItem('posts-publication-sort')||'newest'};
    const token = ++generation,
        root = ensurePostsPage(),
        head = node("header", "posts-header"),
        title = node("div");
    title.append(
        node("p", "posts-muted", getGroupName(channel)),
        node("h1", "posts-heading", id ? "Публикация" : "Посты"),
    );
    head.append(
        title,
        button("Галерея канала", () =>
            navigate("/viewer/" + encodeURIComponent(channel)),
        ),
    );
    const body = node("section");
    root.replaceChildren(head, body);
    body.append(node("p", "posts-muted", "Загрузка…"));
    try {
        if (!id) {
            const rows = await request(
                "/api/posts?" + new URLSearchParams({ channel, ...query }),
            );
            if (token !== generation) return;
            if ((query.message || query.download) && rows.length) {
                navigate(
                    "/posts/" + encodeURIComponent(channel) + "/" + rows[0].ID,
                );
                return;
            }
            body.replaceChildren();
            const sort=node('select','posts-select');sort.setAttribute('aria-label','Порядок по дате публикации');sort.style.width='auto';
            for(const [value,text] of [['newest','Сначала новые'],['oldest','Сначала старые']]){const opt=node('option','',text);opt.value=value;sort.append(opt);}
            sort.value=query.order||localStorage.getItem('posts-publication-sort')||'newest';sort.onchange=()=>{localStorage.setItem('posts-publication-sort',sort.value);navigate('/posts/'+encodeURIComponent(channel)+'?order='+sort.value);};body.append(sort);
            const grid = node("div", "posts-grid");
            if (!rows.length)
                body.append(
                    node("p", "posts-empty", "Сохранённых постов пока нет"),
                );
            for (const row of rows) {
                const card = node("a", "posts-card");
                card.href =
                    "#/posts/" + encodeURIComponent(channel) + "/" + row.ID;
                const cover = node("div", "posts-preview");
                cover.append(
                    row.Preview
                        ? media(row.PreviewKind, row.Preview, true)
                        : node(
                              "span",
                              "posts-muted",
                              row.Photos || row.Videos
                                  ? "Медиа загружается"
                                  : "Текстовая публикация",
                          ),
                );
                const copy = node("div", "posts-card-body");
                copy.append(node('p','posts-muted',row.Date?new Date(row.Date*1000).toLocaleString():'Дата публикации неизвестна'));
                copy.append(
                    node(
                        "p",
                        "posts-card-caption",
                        row.Caption || "Без описания",
                    ),
                    node(
                        "p",
                        "posts-muted",
                        [
                            row.Photos ? row.Photos + " фото" : "",
                            row.Videos ? row.Videos + " видео" : "",
                        ]
                            .filter(Boolean)
                            .join(" · ") || "Только текст",
                    ),
                );
                card.append(cover, copy);
                grid.append(card);
            }
            body.append(grid);
            if (rows.length === 50)
                body.append(
                    button("Следующие посты", () =>
                        navigate(
                            "/posts/" +
                                encodeURIComponent(channel) +
                                "?offset=" + (Number(query.offset||0)+50) + '&order=' + sort.value,
                        ),
                    ),
                );
            return;
        }
        const data = await request(
            "/api/posts/" +
                id +
                (query.version
                    ? "?version=" + encodeURIComponent(query.version)
                    : ""),
        );
        if (token !== generation) return;
        body.replaceChildren(
            button("← Посты канала", () => openPosts(channel)),
        );
        const layout = node("div", "posts-detail"),
            gallery = node("section", "posts-gallery"),
            aside = node("aside", "posts-aside");
        renderPostGallery(gallery, data.items.filter((i) => i.Kind));
        const description = node("section", "posts-panel");
        description.append(node("h2", "posts-label", "Описание"));
        const texts = [
            ...new Set(data.items.map((i) => i.Caption).filter(Boolean)),
        ];
        for (const text of texts)
            description.append(node("p", "posts-description", text));
        if (!texts.length)
            description.append(
                node("p", "posts-muted", "Описание отсутствует"),
            );
        const info = node("section", "posts-panel");
        info.append(node('p','posts-muted',data.publishedAt?'Опубликовано · '+new Date(data.publishedAt*1000).toLocaleString():'Дата публикации неизвестна'));
        info.append(node("h2", "posts-label", "История публикации"));
        const select = node("select", "posts-select");
        select.setAttribute("aria-label", "Версия публикации");
        for (const v of data.versions) {
            const opt = node(
                "option",
                "",
                (v.Current ? "Текущая · " : "") +
                    new Date(v.Date * 1000).toLocaleString(),
            );
            opt.value = v.ID;
            opt.selected = v.ID === data.selected;
            select.append(opt);
        }
        select.onchange = () =>
            navigate(
                "/posts/" +
                    encodeURIComponent(channel) +
                    "/" +
                    id +
                    "?version=" +
                    select.value,
            );
        info.append(
            select,
            node(
                "p",
                "posts-muted",
                "Пост № " + id + " · Версия № " + data.selected,
            ),
            node(
                "p",
                "posts-muted",
                "Сообщения Telegram · " +
                    data.items.map((i) => i.MessageID).join(", "),
            ),
        );
        aside.append(description, info);
        layout.append(gallery, aside);
        body.append(layout);
    } catch (e) {
        if (token === generation)
            body.replaceChildren(
                node("p", "posts-empty", e.message),
                button("Повторить", () => renderPosts(channel, id, query)),
            );
    }
}
export async function setupPostHistory() {
    const root = document.getElementById("post-history-setting");
    if (!root) return;
    try {
        const input = node("input", "posts-toggle");
        input.type = "checkbox";
        input.checked = await request("/api/post-history");
        const label = node("label", "posts-setting"),
            text = node("span"),
            status = node("p", "posts-muted");
        status.setAttribute("role", "status");
        text.append(
            node("strong", "", "Сохранять историю постов"),
            node(
                "span",
                "posts-muted",
                "Для всех каналов. Сохранённые версии доступны после отключения.",
            ),
        );
        input.onchange = async () => {
            input.disabled = true;
            try {
                await request("/api/post-history", {
                    method: "PUT",
                    headers: { "Content-Type": "application/json" },
                    body: JSON.stringify(input.checked),
                });
                status.textContent = "Сохранено";
            } catch (e) {
                input.checked = !input.checked;
                status.textContent = e.message;
            } finally {
                input.disabled = false;
            }
        };
        label.append(input, text);
        root.replaceChildren(label, status);
    } catch (e) {
        root.textContent = e.message;
    }
}
