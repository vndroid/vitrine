// The colors for source code. This is a worker: it is as large as the rest of
// the page, so it is only loaded with the first text that needs it, and there
// are texts that take minutes, like a word of 50,000 letters in some languages.
// The page stops it then (see lib/ext/preview/highlight.js).
import hljs from 'highlight.js/lib/core';
import apache from 'highlight.js/lib/languages/apache';
import bash from 'highlight.js/lib/languages/bash';
import c from 'highlight.js/lib/languages/c';
import cmake from 'highlight.js/lib/languages/cmake';
import cpp from 'highlight.js/lib/languages/cpp';
import csharp from 'highlight.js/lib/languages/csharp';
import css from 'highlight.js/lib/languages/css';
import dart from 'highlight.js/lib/languages/dart';
import diff from 'highlight.js/lib/languages/diff';
import dockerfile from 'highlight.js/lib/languages/dockerfile';
import dos from 'highlight.js/lib/languages/dos';
import elixir from 'highlight.js/lib/languages/elixir';
import go from 'highlight.js/lib/languages/go';
import gradle from 'highlight.js/lib/languages/gradle';
import graphql from 'highlight.js/lib/languages/graphql';
import groovy from 'highlight.js/lib/languages/groovy';
import http from 'highlight.js/lib/languages/http';
import ini from 'highlight.js/lib/languages/ini';
import java from 'highlight.js/lib/languages/java';
import javascript from 'highlight.js/lib/languages/javascript';
import json from 'highlight.js/lib/languages/json';
import kotlin from 'highlight.js/lib/languages/kotlin';
import latex from 'highlight.js/lib/languages/latex';
import less from 'highlight.js/lib/languages/less';
import lua from 'highlight.js/lib/languages/lua';
import makefile from 'highlight.js/lib/languages/makefile';
import markdown from 'highlight.js/lib/languages/markdown';
import nginx from 'highlight.js/lib/languages/nginx';
import nix from 'highlight.js/lib/languages/nix';
import objectivec from 'highlight.js/lib/languages/objectivec';
import perl from 'highlight.js/lib/languages/perl';
import pgsql from 'highlight.js/lib/languages/pgsql';
import php from 'highlight.js/lib/languages/php';
import phpTemplate from 'highlight.js/lib/languages/php-template';
import powershell from 'highlight.js/lib/languages/powershell';
import properties from 'highlight.js/lib/languages/properties';
import protobuf from 'highlight.js/lib/languages/protobuf';
import python from 'highlight.js/lib/languages/python';
import r from 'highlight.js/lib/languages/r';
import ruby from 'highlight.js/lib/languages/ruby';
import rust from 'highlight.js/lib/languages/rust';
import scala from 'highlight.js/lib/languages/scala';
import scss from 'highlight.js/lib/languages/scss';
import shell from 'highlight.js/lib/languages/shell';
import sql from 'highlight.js/lib/languages/sql';
import swift from 'highlight.js/lib/languages/swift';
import tcl from 'highlight.js/lib/languages/tcl';
import typescript from 'highlight.js/lib/languages/typescript';
import xml from 'highlight.js/lib/languages/xml';
import yaml from 'highlight.js/lib/languages/yaml';

const languages = {
    apache, bash, c, cmake, cpp, csharp, css, dart, diff, dockerfile, dos, elixir, go, gradle, graphql, groovy, http,
    ini, java, javascript, json, kotlin, latex, less, lua, makefile, markdown, nginx, nix, objectivec, perl, pgsql, php,
    'php-template': phpTemplate, powershell, properties, protobuf, python, r, ruby, rust, scala, scss, shell, sql, swift,
    tcl, typescript, xml, yaml
};
Object.keys(languages).forEach(name => hljs.registerLanguage(name, languages[name]));

// extensions and whole names highlight.js does not know as aliases
const names = {
    apache: ['.htaccess', 'apache2.conf', 'httpd.conf'],
    bash: ['bsh', 'csh', 'fish', 'ksh', 'shar'],
    cmake: ['cmakelists.txt'],
    dockerfile: ['containerfile'],
    groovy: ['jenkinsfile'],
    http: ['rest'],
    ini: ['cfg', 'cnf', 'conf', 'env', 'repo', 'service', 'timer'],
    json: ['jsonl', 'ndjson', 'webmanifest'],
    makefile: ['gnumakefile'],
    nginx: ['nginx.conf'],
    objectivec: ['m'],
    perl: ['pm'],
    pgsql: ['psql'],
    'php-template': ['php'], // with the HTML around the code
    powershell: ['psm1'],
    protobuf: ['proto'],
    python: ['pyi', 'pyw'],
    ruby: ['gemfile', 'rakefile'],
    scss: ['sass'],
    xml: ['csproj', 'fsproj', 'svelte', 'vbproj', 'vue']
};
const byName = new Map();
Object.keys(names).forEach(language => names[language].forEach(name => byName.set(name, language)));

const find = name => byName.get(name) || hljs.getLanguage(name) && name;

const findForFile = (label, text) => {
    const name = label.toLowerCase();
    const parts = name.split('.');
    if (name.endsWith('.ts') && text.startsWith('<?xml')) {
        return 'xml'; // a translation of Qt
    }
    // dockerfile.dev, but dev.dockerfile as well
    return byName.get(name) || find(parts[parts.length - 1]) || (parts[0] === 'dockerfile' ? 'dockerfile' : null);
};

// Answers with the escaped text with elements for the colors, or null if the
// language is not known: guessing it takes long and is often wrong.
globalThis.onmessage = ({data: {id, text, label, language}}) => {
    globalThis.postMessage({id, isStarted: true});
    const found = label ? findForFile(label, text) : find((language || '').toLowerCase());
    const html = found ? hljs.highlight(text, {language: found, ignoreIllegals: true}).value : null;
    globalThis.postMessage({id, html});
};
