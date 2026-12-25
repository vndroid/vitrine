import createDOMPurify from 'dompurify';


const purifier = createDOMPurify(global.window);

// Content of the files is not trusted. DOMPurify keeps style elements and
// the id and name attributes by default: a style element restyles the whole
// page, and an id or a name can shadow an element of the page that the script
// looks up by it. Both are dropped. With strict the style attribute goes too,
// since a fixed position can cover the page.
const lenient = {FORBID_TAGS: ['style'], FORBID_ATTR: ['id', 'name']};
// A form in a file could ask visitors for their password, so strict drops all
// fields and buttons, except the disabled checkboxes of task lists.
const strict = {
    FORBID_TAGS: ['style', 'form', 'button', 'select', 'option', 'optgroup', 'datalist', 'textarea', 'dialog'],
    FORBID_ATTR: ['id', 'name', 'style']
};

purifier.addHook('uponSanitizeElement', (node, {tagName}, config) => {
    if (tagName === 'input' && config.FORBID_TAGS.includes('form') && !(node.type === 'checkbox' && node.disabled)) {
        node.remove();
    }
});

const sanitize_html = (html, isStrict = false) => purifier.sanitize(html, isStrict ? strict : lenient);

export default {
    sanitizeHtml: sanitize_html
};
