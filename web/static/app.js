(function () {
    'use strict';

    function bindGallery() {
        const main = document.getElementById('gallery-main');
        if (!main) return;
        const thumbs = Array.from(document.querySelectorAll('[data-gallery-thumb]'));
        const urls = thumbs.length ? thumbs.map((t) => t.getAttribute('data-gallery-thumb')) : [main.src];
        let idx = 0;

        const lightbox = document.getElementById('lightbox');
        const lbImg = document.getElementById('lightbox-img');

        const show = (next) => {
            idx = (next + urls.length) % urls.length;
            main.src = urls[idx];
            thumbs.forEach((el, i) => {
                el.classList.toggle('border-brand-600', i === idx);
                el.classList.toggle('ring-2', i === idx);
                el.classList.toggle('ring-brand-200', i === idx);
            });
            if (lbImg && !lightbox.classList.contains('hidden')) {
                lbImg.src = urls[idx];
            }
        };

        thumbs.forEach((btn, i) => btn.addEventListener('click', () => show(i)));
        const prev = document.getElementById('gallery-prev');
        const next = document.getElementById('gallery-next');
        if (prev) prev.addEventListener('click', () => show(idx - 1));
        if (next) next.addEventListener('click', () => show(idx + 1));

        if (!lightbox || !lbImg) return;
        const open = () => {
            lbImg.src = urls[idx];
            lightbox.classList.remove('hidden');
            lightbox.classList.add('flex');
            document.body.classList.add('overflow-hidden');
        };
        const close = () => {
            lightbox.classList.add('hidden');
            lightbox.classList.remove('flex');
            document.body.classList.remove('overflow-hidden');
        };

        main.addEventListener('click', open);
        const zoom = document.getElementById('gallery-zoom');
        if (zoom) zoom.addEventListener('click', open);
        document.getElementById('lightbox-close').addEventListener('click', close);
        lightbox.addEventListener('click', (e) => {
            if (e.target === lightbox) close();
        });
        const lbPrev = document.getElementById('lightbox-prev');
        const lbNext = document.getElementById('lightbox-next');
        if (lbPrev) lbPrev.addEventListener('click', (e) => { e.stopPropagation(); show(idx - 1); });
        if (lbNext) lbNext.addEventListener('click', (e) => { e.stopPropagation(); show(idx + 1); });

        document.addEventListener('keydown', (e) => {
            const isOpen = !lightbox.classList.contains('hidden');
            if (e.key === 'Escape' && isOpen) close();
            if (e.key === 'ArrowLeft' && (isOpen || thumbs.length > 1)) show(idx - 1);
            if (e.key === 'ArrowRight' && (isOpen || thumbs.length > 1)) show(idx + 1);
        });
    }

    function closeNotifPanel() {
        const panel = document.getElementById('notif-panel');
        const btn = document.getElementById('notif-btn');
        if (!panel) return;
        panel.classList.add('hidden');
        if (btn) btn.setAttribute('aria-expanded', 'false');
    }

    function bindNotifications() {
        const btn = document.getElementById('notif-btn');
        const panel = document.getElementById('notif-panel');
        if (!btn || !panel) return;

        btn.addEventListener('click', (e) => {
            if (!panel.classList.contains('hidden') && panel.innerHTML.trim() !== '') {
                e.preventDefault();
                e.stopPropagation();
                closeNotifPanel();
            }
        }, true);

        document.addEventListener('click', (e) => {
            if (!panel.classList.contains('hidden') && !panel.contains(e.target) && !btn.contains(e.target)) {
                closeNotifPanel();
            }
        });

        document.body.addEventListener('click', (e) => {
            if (e.target.closest('#notif-close')) {
                closeNotifPanel();
            }
        });

        document.body.addEventListener('htmx:afterSwap', (e) => {
            if (e.detail && e.detail.target === panel) {
                panel.classList.remove('hidden');
                btn.setAttribute('aria-expanded', 'true');
            }
        });
        
    }    function bindDormCombobox() {
        document.querySelectorAll('[data-dorm-combobox]').forEach((box) => {
            const search = box.querySelector('[data-dorm-search]');
            const hidden = box.querySelector('[data-dorm-hidden]');
            const options = box.querySelector('ul[id^="dorm-options-"]');
            const selected = box.querySelector('[data-dorm-selected]');
            if (!search || !hidden || !options) return;
            const emptyHint = selected ? selected.textContent : '';
            let lastCommitted = search.value;

            const show = () => options.classList.remove('hidden');
            const hide = () => options.classList.add('hidden');

            const onFocus = () => {
                show();
                if (lastCommitted && search.value === lastCommitted) {
                    search.select();
                }
            };
            search.addEventListener('focus', onFocus);
            search.addEventListener('click', onFocus);
            search.addEventListener('input', () => {
                show();
                if (hidden.value && search.value !== lastCommitted) {
                    hidden.value = '';
                    if (selected) {
                        selected.textContent = emptyHint;
                        selected.className = 'mt-1 text-xs text-slate-400';
                    }
                }
            });

            options.addEventListener('click', (e) => {
                const btn = e.target.closest('[data-dorm-option]');
                if (!btn) return;
                hidden.value = btn.getAttribute('data-id');
                search.value = btn.getAttribute('data-label');
                lastCommitted = search.value;
                if (selected) {
                    selected.textContent = 'Выбрано: ' + lastCommitted;
                    selected.className = 'mt-1 text-xs text-emerald-700';
                }
                hide();
            });

            document.addEventListener('click', (e) => {
                if (!box.contains(e.target)) hide();
            });
        });
    }

    function bindPriceHint() {
        const radios = document.querySelectorAll('input[name="deal_type"][data-requires-price]');
        const price = document.getElementById('price');
        const wrapper = document.getElementById('price-wrapper');
        if (!radios.length || !price) return;
        const sync = () => {
            const checked = document.querySelector('input[name="deal_type"]:checked');
            const required = checked && checked.getAttribute('data-requires-price') === 'true';
            price.required = required;
            wrapper.style.opacity = required ? '1' : '0.45';
            if (!required) price.value = '';
        };
        radios.forEach((r) => r.addEventListener('change', sync));
        sync();
    }

    function bindPhotoPreview() {
        document.querySelectorAll('input[type="file"][data-preview-target]').forEach((input) => {
            const preview = document.getElementById(input.getAttribute('data-preview-target'));
            const errorBox = input.getAttribute('data-error-target') ? document.getElementById(input.getAttribute('data-error-target')) : null;
            const counter = input.getAttribute('data-counter-target') ? document.getElementById(input.getAttribute('data-counter-target')) : null;
            if (!preview) return;

            const maxFiles = parseInt(input.getAttribute('data-max-files') || '1', 10);
            const maxMB = parseFloat(input.getAttribute('data-max-mb') || '10');
            const maxBytes = maxMB * 1024 * 1024;
            const existing = document.querySelectorAll('button[form^="delete-photo-"]').length;
            const dt = new DataTransfer();

            const showError = (msg) => {
                if (!errorBox) return;
                errorBox.textContent = msg;
                errorBox.classList.remove('hidden');
            };
            const clearError = () => {
                if (!errorBox) return;
                errorBox.textContent = '';
                errorBox.classList.add('hidden');
            };

            const render = () => {
                preview.innerHTML = '';
                Array.from(dt.files).forEach((file, idx) => {
                    const card = document.createElement('div');
                    card.className = 'relative border border-slate-300 rounded overflow-hidden bg-slate-50';
                    const url = URL.createObjectURL(file);
                    const img = document.createElement('img');
                    img.src = url;
                    img.alt = file.name;
                    img.title = file.name + ' (' + (file.size / 1048576).toFixed(1) + ' МБ)';
                    img.className = 'w-full aspect-square object-cover';
                    img.onload = () => URL.revokeObjectURL(url);
                    const del = document.createElement('button');
                    del.type = 'button';
                    del.textContent = '×';
                    del.title = 'Убрать фото из очереди';
                    del.className = 'absolute top-1 right-1 bg-white/90 text-red-600 border border-red-300 rounded w-6 h-6 text-sm font-bold hover:bg-red-50';
                    del.addEventListener('click', () => {
                        dt.items.remove(idx);
                        input.files = dt.files;
                        clearError();
                        render();
                    });
                    card.appendChild(img);
                    card.appendChild(del);
                    preview.appendChild(card);
                });
                if (counter) {
                    if (maxFiles === 1) {
                        counter.textContent = dt.files.length ? '1 фото выбрано' : '';
                    } else {
                        const left = Math.max(0, maxFiles - existing - dt.files.length);
                        counter.textContent = 'Новых: ' + dt.files.length + ' · можно добавить ещё: ' + left;
                    }
                }
            };

            const addFiles = (fileList) => {
                const incoming = Array.from(fileList || []);
                if (!incoming.length) return;
                clearError();
                for (const file of incoming) {
                    const okType = ['image/jpeg', 'image/png'].includes(file.type) || /\.(jpe?g|png)$/i.test(file.name);
                    if (!okType) {
                        showError('Файл «' + file.name + '» не поддерживается: выберите изображение JPEG или PNG.');
                        continue;
                    }
                    if (file.size > maxBytes) {
                        showError('Файл «' + file.name + '» весит ' + (file.size / 1048576).toFixed(1) + ' МБ — превышен максимальный размер ' + maxMB + ' МБ.');
                        continue;
                    }
                    const dup = Array.from(dt.files).some((f) => f.name === file.name && f.size === file.size && f.lastModified === file.lastModified);
                    if (dup) continue;
                    if (maxFiles === 1) {
                        dt.items.clear();
                        dt.items.add(file);
                        break;
                    }
                    if (existing + dt.files.length >= maxFiles) {
                        showError('Достигнут лимит: в объявлении может быть не более ' + maxFiles + ' фотографий.');
                        break;
                    }
                    dt.items.add(file);
                }
                input.files = dt.files;
                render();
            };

            input.addEventListener('change', () => addFiles(input.files));

            const dz = document.querySelector('[data-dropzone="' + input.id + '"]');
            if (dz) {
                const highlight = (on) => {
                    dz.classList.toggle('border-brand-500', on);
                    dz.classList.toggle('bg-brand-50', on);
                };
                dz.addEventListener('dragenter', (e) => { e.preventDefault(); e.stopPropagation(); highlight(true); });
                dz.addEventListener('dragover', (e) => { e.preventDefault(); e.stopPropagation(); highlight(true); });
                dz.addEventListener('dragleave', (e) => { e.preventDefault(); e.stopPropagation(); highlight(false); });
                dz.addEventListener('drop', (e) => {
                    e.preventDefault();
                    e.stopPropagation();
                    highlight(false);
                    if (e.dataTransfer) addFiles(e.dataTransfer.files);
                });
            }

            const form = input.closest('form');
            if (form) {
                form.addEventListener('submit', (e) => {
                    const tooBig = Array.from(input.files).some((f) => f.size > maxBytes);
                    if (tooBig || existing + input.files.length > maxFiles) {
                        e.preventDefault();
                        showError('Проверьте размер и количество выбранных фотографий перед отправкой.');
                    }
                });
            }
        });
    }

    function bindFiltersToggle() {
        const btn = document.getElementById('filters-toggle');
        const panel = document.getElementById('feed-filters-panel');
        const chevron = document.getElementById('filters-chevron');
        if (!btn || !panel) return;

        const setOpen = (open) => {
            panel.classList.toggle('hidden', !open);
            btn.setAttribute('aria-expanded', String(open));
            if (chevron) chevron.style.transform = open ? 'rotate(180deg)' : '';
        };

        btn.addEventListener('click', () => {
            setOpen(panel.classList.contains('hidden'));
        });

        document.body.addEventListener('htmx:afterSwap', (e) => {
            if (e.detail && e.detail.target && e.detail.target.id === 'listing-results' && window.innerWidth < 1024) {
                setOpen(false);
            }
        });
    }

    document.addEventListener('DOMContentLoaded', () => {
        bindGallery();
        bindNotifications();
        bindDormCombobox();
        bindPriceHint();
        bindPhotoPreview();
        bindFiltersToggle();
    });
})();