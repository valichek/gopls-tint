-- writes every semantic token of $TOKENS_FILES, with the color neovim draws it in, to $TOKENS_OUT
local function color_at(buf, row, col)
  local top, color = -1, ''
  for _, mark in ipairs(vim.inspect_pos(buf, row, col).semantic_tokens) do
    local fg = vim.api.nvim_get_hl(0, { name = mark.opts.hl_group, link = false }).fg
    if fg and mark.opts.priority > top then
      top, color = mark.opts.priority, ('#%06X'):format(fg)
    end
  end
  return color
end

local function tokens_of(path)
  vim.cmd.edit(vim.fn.fnameescape(path))
  local buf = vim.api.nvim_get_current_buf()
  local lines = vim.api.nvim_buf_get_lines(buf, 0, -1, true)

  local function collect()
    vim.cmd.redraw()
    local tokens = {}
    for row, line in ipairs(lines) do
      for col = 0, #line - 1 do
        for _, t in ipairs(vim.lsp.semantic_tokens.get_at_pos(buf, row - 1, col) or {}) do
          if t.start_col == col then
            local modifiers = vim.tbl_keys(t.modifiers)
            table.sort(modifiers)
            tokens[#tokens + 1] = {
              line = row,
              text = line:sub(col + 1, t.end_col),
              type = t.type,
              modifiers = table.concat(modifiers, ' '),
              color = color_at(buf, row - 1, col),
            }
          end
        end
      end
    end
    return tokens
  end

  -- neovim asks for the visible range and for the whole file, so wait until two reads in a row agree
  local last
  local settled = vim.wait(60000, function()
    local now = collect()
    local same = #now > 0 and vim.deep_equal(now, last)
    last = now
    return same
  end, 500)
  assert(settled, path .. ': no semantic tokens from gopls')
  return last
end

vim.api.nvim_create_autocmd('VimEnter', {
  callback = vim.schedule_wrap(function()
    local ok, err = xpcall(function()
      vim.o.termguicolors = true
      vim.o.lines = 200
      vim.o.columns = 300
      vim.cmd.colorscheme('habamax')
      vim.lsp.enable('gopls')
      local out = {}
      for _, path in ipairs(vim.split(vim.env.TOKENS_FILES, '\n')) do
        out[path] = tokens_of(path)
      end
      vim.fn.writefile({ vim.json.encode(out) }, vim.env.TOKENS_OUT)
    end, debug.traceback)
    if not ok then
      io.stderr:write(err .. '\n')
    end
    vim.cmd(ok and 'qall!' or 'cquit 1')
  end),
})
