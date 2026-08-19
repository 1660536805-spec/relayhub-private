# RelayHub 前端静态预览服务器
# 用法: python3 serve_web.py [PORT]
import http.server
import socketserver
import os
import sys

PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 3001
WEB_DIR = os.path.join(os.path.dirname(os.path.abspath(__file__)), "web", "dist")

os.chdir(WEB_DIR)

class SPAHandler(http.server.SimpleHTTPRequestHandler):
    def do_GET(self):
        path = self.path.split("?")[0].split("#")[0]
        file_path = os.path.join(WEB_DIR, path.lstrip("/"))
        if os.path.isfile(file_path):
            return super().do_GET()
        self.path = "/index.html"
        return super().do_GET()

    def log_message(self, format, *args):
        print(f"[{self.log_date_time_string()}] {format % args}")

with socketserver.TCPServer(("", PORT), SPAHandler) as httpd:
    print(f"RelayHub 前端预览服务已启动: http://localhost:{PORT}")
    print(f"静态目录: {WEB_DIR}")
    print("按 Ctrl+C 停止")
    httpd.serve_forever()
