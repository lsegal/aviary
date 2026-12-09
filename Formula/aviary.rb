# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.131'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.131/aviary_v1.0.131_darwin_arm64.tar.gz'
      sha256 'aa22b40a3dea3fc3ca36d724c142f029f472ea62c31a0dbb8db393f6b8b30150'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.131/aviary_v1.0.131_darwin_amd64.tar.gz'
      sha256 '78a3459e8a07b8ad3b4236c395ce07e5cb4248a059de67320e35cd05ac916785'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.131/aviary_v1.0.131_linux_arm64.tar.gz'
      sha256 '467369dd7f9d00d25e1509e0911be3d0365ea8ea7f69a733844b53369c7092da'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.131/aviary_v1.0.131_linux_amd64.tar.gz'
      sha256 '69c4e56256fd3a8bcc61cf5e15b24c724379a145beec700d7f83d28cbac88584'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
