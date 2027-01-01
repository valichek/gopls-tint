--- @since 26.8.15
-- code with line numbers, drawn by bat; yazi's own previews stay for what bat can't show

local M = {}

-- a whole json document on one line reads better the way yazi's json preview lays it out
local function minified(job)
	if job.mime ~= "application/json" then
		return false
	end
	local file = io.open(tostring(job.file.path), "r")
	local head = file and file:read(4096) or ""
	if file then
		file:close()
	end
	return not head:find("\n%s*%S")
end

local function count_lines(path)
	local n = 0
	for _ in io.lines(path) do
		n = n + 1
	end
	return n
end

function M:peek(job)
	if minified(job) then
		return require("json"):peek(job)
	end

	local path, rows = tostring(job.file.path), job.area.h
	local output = Command("bat")
		:arg({
			"--no-config", "--color=always", "--decorations=always", "--theme=darcula",
			"--style=numbers", "--paging=never", "--wrap=never", "--strip-ansi=always", "--tabs=" .. rt.preview.tab_size,
			"--line-range=" .. (job.skip + 1) .. ":" .. (job.skip + rows),
			"--", path,
		})
		:stdout(Command.PIPED)
		:stderr(Command.PIPED)
		:output()
	if not output or not output.status.success then
		return require("code"):peek(job)
	end

	local _, got = output.stdout:gsub("\n", "")
	if job.skip > 0 and got < rows then
		local total = got > 0 and job.skip + got or count_lines(path)
		local bound = math.max(0, total - rows)
		if bound < job.skip then
			return ya.emit("peek", { bound, only_if = job.file.url, upper_bound = true })
		end
	elseif got == 0 then
		return require("code"):peek(job)
	end
	ya.preview_widget(job, ui.Text.parse(output.stdout):area(job.area))
end

function M:seek(job) require("code"):seek(job) end

return M
