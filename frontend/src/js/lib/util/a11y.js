const doc = global.window.document;

// Turns an element with a click handler into a button for the keyboard and for
// screen readers. Its name is the text l10nKey in the language of the page.
const as_button = ($el, l10nKey) => {
    if (l10nKey) {
        $el.addCls('l10n_al-' + l10nKey);
    }
    return $el
        .attr('role', 'button')
        .attr('tabindex', '0')
        .on('keydown', ev => {
            const isPlain = !ev.ctrlKey && !ev.metaKey && !ev.altKey;
            if (ev.target === ev.currentTarget && isPlain && (ev.key === 'Enter' || ev.key === ' ')) {
                ev.preventDefault();
                if (!ev.repeat) {
                    ev.currentTarget.click();
                }
            }
        });
};

const has_focus = el => !!el && el.contains(doc.activeElement);

// Focuses an element without moving the page.
const focus = el => el && el.focus({preventScroll: true});

export default {
    asButton: as_button,
    hasFocus: has_focus,
    focus
};
