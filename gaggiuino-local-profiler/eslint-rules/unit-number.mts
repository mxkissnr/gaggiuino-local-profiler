// #2685: a number shown with a unit must use the decimal sign of the app
// language, so it goes through a shared formatter (public-src/utils.ts). The
// rule checks every `${value} <unit>` in a template, tagged or not.
import { AST_NODE_TYPES, type TSESLint, type TSESTree } from '@typescript-eslint/utils';

const UNIT = /^\s?(?:g|kg|ml|ml\/s|bar|°C|€)(?![\w-])/;
// Locale-aware formatters, and roundings that leave no decimals.
const FORMATTERS = new Set(['formatDecimal', 'localDecimal', '_formatNumber', 'toLocaleString', 'round', 'floor', 'ceil']);
// Wrappers that pass their argument through unchanged.
const WRAPPERS = new Set(['esc', 'String']);

function calleeName(call: TSESTree.CallExpression): string | null {
  const callee = call.callee;
  if (callee.type === AST_NODE_TYPES.Identifier) return callee.name;
  return callee.type === AST_NODE_TYPES.MemberExpression && callee.property.type === AST_NODE_TYPES.Identifier
    ? callee.property.name
    : null;
}

function isFormatted(node: TSESTree.Node, sourceCode: Readonly<TSESLint.SourceCode>): boolean {
  if (node.type === AST_NODE_TYPES.Identifier) {
    // `const w = formatDecimal(...)`, used below it.
    const variable = sourceCode.getScope(node).references.find(r => r.identifier === node)?.resolved;
    const def = variable?.defs[0]?.node;
    return def?.type === AST_NODE_TYPES.VariableDeclarator && def.parent.kind === 'const'
      && def.init !== null && isFormatted(def.init, sourceCode);
  }
  if (node.type === AST_NODE_TYPES.ConditionalExpression) return isFormatted(node.consequent, sourceCode) && isFormatted(node.alternate, sourceCode);
  if (node.type === AST_NODE_TYPES.Literal) return true;
  if (node.type !== AST_NODE_TYPES.CallExpression) return false;
  const name = calleeName(node);
  if (name === null) return false;
  return FORMATTERS.has(name) || (WRAPPERS.has(name) && node.arguments[0] !== undefined && isFormatted(node.arguments[0], sourceCode));
}

export const unitNumberRule: TSESLint.RuleModule<'unformatted', []> = {
  meta: {
    type: 'problem',
    docs: { description: 'Numbers shown with a unit go through formatDecimal() or localDecimal()' },
    messages: {
      unformatted: 'Use formatDecimal() or localDecimal() for a number shown with a unit, so it gets the decimal sign of the app language (#2685).',
    },
    schema: [],
  },
  defaultOptions: [],
  create(context) {
    return {
      TemplateLiteral(node) {
        node.expressions.forEach((expression, i) => {
          if (UNIT.test(node.quasis[i + 1]?.value.raw ?? '') && !isFormatted(expression, context.sourceCode)) {
            context.report({ node: expression, messageId: 'unformatted' });
          }
        });
      },
    };
  },
};
