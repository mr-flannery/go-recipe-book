// Recipe Markdown Editor with custom syntax support
// Uses EasyMDE (https://github.com/Ionaru/easy-markdown-editor)

(function() {
    'use strict';

    let editors = {};
    let popups = {};

    function customPreviewRender(plainText) {
        // The default renderer reads this.options, which the bare prototype lacks.
        const html = EasyMDE.prototype.markdown.call({ options: {} }, plainText);
        return DOMPurify.sanitize(html, {
            USE_PROFILES: { html: true },
            ALLOW_DATA_ATTR: false,
            ADD_ATTR: ['target'],
            FORBID_TAGS: ['style', 'form'],
            FORBID_ATTR: ['style']
        });
    }

    function initEditor(textareaId, options = {}) {
        const textarea = document.getElementById(textareaId);
        if (!textarea) {
            console.error('RecipeEditor: Textarea not found:', textareaId);
            return null;
        }

        const editor = new EasyMDE({
            element: textarea,
            minHeight: options.minHeight || '300px',
            placeholder: options.placeholder || 'Write your content here...',
            spellChecker: false,
            autoDownloadFontAwesome: false,
            status: false,
            toolbar: [
                'bold', 'italic', 'heading', '|',
                'quote', 'unordered-list', 'ordered-list', '|',
                'link', 'table', '|',
                ...(options.previewId ? [] : ['preview']), 'guide'
            ],
            previewRender: customPreviewRender,
            forceSync: true,
            autofocus: false,
            tabSize: 2
        });

        editors[textareaId] = editor;

        if (options.previewId) {
            setupPreview(editor, document.getElementById(options.previewId), options.previewURL);
        }

        // Set up autocomplete after a short delay to ensure DOM is ready
        setTimeout(function() {
            setupAutocomplete(editor, textareaId, Boolean(options.suggestsIngredients));
        }, 100);

        // Hide sticky actions when editor is focused on mobile
        const stickyActions = document.querySelector('.sticky-actions');
        if (stickyActions) {
            const isMobile = function() {
                return window.matchMedia('(max-width: 768px)').matches;
            };
            editor.codemirror.on('focus', function() {
                if (isMobile()) {
                    stickyActions.classList.add('hidden');
                }
            });
            editor.codemirror.on('blur', function() {
                stickyActions.classList.remove('hidden');
            });
        }

        return editor;
    }

    // The server renders the preview, so that it always matches the recipe page.
    function setupPreview(editor, preview, url) {
        let debounceTimer = null;
        let latestRequest = 0;

        async function update() {
            const request = ++latestRequest;
            const languageSelect = document.getElementById('language');
            const fields = { language: languageSelect ? languageSelect.value : preview.dataset.language || '' };
            Object.keys(editors).forEach(function(id) { fields[id] = editors[id].value(); });
            try {
                const response = await fetch(url, { method: 'POST', body: new URLSearchParams(fields) });
                const html = await response.text();
                if (response.ok && !response.redirected && request === latestRequest) {
                    preview.innerHTML = html;
                }
            } catch (error) {
                console.error('RecipeEditor: Preview failed:', error);
            }
        }

        function scheduleUpdate() {
            clearTimeout(debounceTimer);
            debounceTimer = setTimeout(update, 300);
        }

        editor.codemirror.on('change', scheduleUpdate);
        // The amounts in the instructions come from the ingredients, which are initialized first.
        const ingredients = editors.ingredients;
        if (ingredients && ingredients !== editor) {
            ingredients.codemirror.on('change', scheduleUpdate);
            document.getElementById('language')?.addEventListener('change', scheduleUpdate);
        }

        preview.addEventListener('click', function(event) {
            const option = event.target.closest('[data-reference]');
            if (option) {
                insertReference(editor.codemirror, option.closest('.unclear-mention').dataset, option.dataset.reference);
            }
        });
    }

    function insertReference(codemirror, mention, reference) {
        const line = Number(mention.line) - 1;
        const start = { line: line, ch: Number(mention.start) };
        const end = { line: line, ch: Number(mention.end) };
        // The text may have changed since the preview was rendered.
        if (codemirror.getRange(start, end) === mention.text) {
            codemirror.replaceRange(reference, start, end);
        }
    }

    function setupAutocomplete(editor, editorId, suggestsIngredients) {
        const popup = document.createElement('div');
        popup.className = 'autocomplete-popup';
        popup.id = 'autocomplete-' + editorId;
        popup.innerHTML = '<div class="autocomplete-list"></div>';
        document.body.appendChild(popup);

        let debounceTimer = null;
        popups[editorId] = popup;

        function checkForTriggers() {
            const cursor = editor.codemirror.getCursor();
            const line = editor.codemirror.getLine(cursor.line).slice(0, cursor.ch);

            const recipeMatch = line.match(/\[\[([^\]|]*)$/);
            if (recipeMatch) {
                suggestRecipes(popup, editor, recipeMatch[1]);
            } else if (suggestsIngredients) {
                suggestIngredients(popup, editor, line.replace(/^\s*(?:[-+*]|\d+[.)])\s+/, ''));
            } else {
                hideAutocomplete(popup);
            }
        }

        editor.codemirror.on('change', function(_, change) {
            clearTimeout(debounceTimer);
            // Phones compose words instead of typing single letters. Everything else, like pasting, needs no suggestions.
            if (/^[+*]/.test(change.origin || '')) {
                debounceTimer = setTimeout(checkForTriggers, 150);
            } else {
                hideAutocomplete(popup);
            }
        });

        // Handle keyboard navigation
        document.addEventListener('keydown', function(event) {
            if (!popup.classList.contains('visible')) return;

            const items = popup.querySelectorAll('.autocomplete-item');
            if (items.length === 0) return;

            const selected = popup.querySelector('.autocomplete-item.selected');
            let selectedIndex = Array.from(items).indexOf(selected);

            switch (event.key) {
                case 'ArrowDown':
                    event.preventDefault();
                    event.stopPropagation();
                    if (selected) selected.classList.remove('selected');
                    selectedIndex = (selectedIndex + 1) % items.length;
                    items[selectedIndex]?.classList.add('selected');
                    items[selectedIndex]?.scrollIntoView({ block: 'nearest' });
                    break;
                case 'ArrowUp':
                    event.preventDefault();
                    event.stopPropagation();
                    if (selected) selected.classList.remove('selected');
                    selectedIndex = selectedIndex <= 0 ? items.length - 1 : selectedIndex - 1;
                    items[selectedIndex]?.classList.add('selected');
                    items[selectedIndex]?.scrollIntoView({ block: 'nearest' });
                    break;
                case 'Enter':
                case 'Tab':
                    if (selected && popup.classList.contains('visible')) {
                        event.preventDefault();
                        event.stopPropagation();
                        selected.click();
                    }
                    break;
                case 'Escape':
                    if (popup.classList.contains('visible')) {
                        event.preventDefault();
                        hideAutocomplete(popup);
                    }
                    break;
            }
        }, true);

        // Close on click outside
        document.addEventListener('click', function(e) {
            const editorWrapper = editor.codemirror.getWrapperElement();
            if (!popup.contains(e.target) && !editorWrapper.contains(e.target)) {
                hideAutocomplete(popup);
            }
        });
    }

    async function fetchJSON(url) {
        const response = await fetch(url);
        if (!response.ok) {
            throw new Error('Search failed: ' + response.status);
        }
        return response.json();
    }

    async function suggestRecipes(popup, editor, query) {
        if (!query) {
            hideAutocomplete(popup);
            return;
        }
        await showSuggestions(popup, editor, async function() {
            const recipes = await fetchJSON('/api/recipes/search?q=' + encodeURIComponent(query));
            return recipes.map(recipe => ({ label: recipe.Title, text: recipe.Title + ']]', replaces: query }));
        }, true);
    }

    async function suggestIngredients(popup, editor, line) {
        if (!line.trim()) {
            hideAutocomplete(popup);
            return;
        }
        await showSuggestions(popup, editor, async function() {
            const found = await fetchJSON('/api/ingredients/search?line=' + encodeURIComponent(line));
            return (found.names || [])
                .filter(name => name !== found.typed_name)
                .map(name => ({ label: name, text: name, replaces: line.slice(line.lastIndexOf(found.typed_name)) }));
        }, false);
    }

    // preselects decides if Enter inserts the first suggestion. For ingredients it has to start a new line.
    async function showSuggestions(popup, editor, load, preselects) {
        const codemirror = editor.codemirror;
        const cursor = codemirror.getCursor();
        const isOutdated = function() {
            const current = codemirror.getCursor();
            return !codemirror.hasFocus() || current.line !== cursor.line || current.ch !== cursor.ch;
        };

        let suggestions = [];
        try {
            suggestions = await load();
        } catch (error) {
            console.error('RecipeEditor:', error);
        }
        if (suggestions.length === 0 || isOutdated()) {
            hideAutocomplete(popup);
            return;
        }

        const list = popup.querySelector('.autocomplete-list');
        list.innerHTML = '';
        suggestions.forEach(function(suggestion, index) {
            const item = document.createElement('div');
            item.className = 'autocomplete-item' + (preselects && index === 0 ? ' selected' : '');
            item.textContent = suggestion.label;

            // Otherwise the editor loses the focus, which closes the keyboard on phones.
            item.addEventListener('mousedown', e => e.preventDefault());
            item.addEventListener('click', function(e) {
                e.stopPropagation();
                const end = codemirror.getCursor();
                codemirror.replaceRange(suggestion.text, { line: end.line, ch: end.ch - suggestion.replaces.length }, end, 'complete');
                hideAutocomplete(popup);
                codemirror.focus();
            });
            list.appendChild(item);
        });
        positionAtCursor(popup, codemirror);
    }

    function positionAtCursor(popup, codemirror) {
        popup.classList.add('visible');
        const cursor = codemirror.cursorCoords(true, 'window');
        // On phones, the keyboard covers a part of the window.
        const viewport = window.visualViewport;
        const bottom = viewport ? viewport.offsetTop + viewport.height : window.innerHeight;
        const fitsBelow = cursor.bottom + popup.offsetHeight + 8 <= bottom;
        popup.style.top = (fitsBelow ? cursor.bottom + 4 : Math.max(0, cursor.top - popup.offsetHeight - 4)) + 'px';
        popup.style.left = Math.max(0, Math.min(cursor.left, window.innerWidth - popup.offsetWidth - 8)) + 'px';
    }

    function hideAutocomplete(popup) {
        popup.classList.remove('visible');
    }

    function getEditor(textareaId) {
        return editors[textareaId];
    }

    function destroyEditor(textareaId) {
        if (editors[textareaId]) {
            editors[textareaId].toTextArea();
            delete editors[textareaId];
        }
        if (popups[textareaId]) {
            popups[textareaId].remove();
            delete popups[textareaId];
        }
    }

    function setupFormShortcuts() {
        const form = document.getElementById('recipe-form');
        if (!form) return;

        document.addEventListener('keydown', function(e) {
            if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
                e.preventDefault();
                form.requestSubmit();
            }
        });
    }

    document.addEventListener('DOMContentLoaded', setupFormShortcuts);

    window.RecipeEditor = {
        init: initEditor,
        get: getEditor,
        destroy: destroyEditor
    };
})();
