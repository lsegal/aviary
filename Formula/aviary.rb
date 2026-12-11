# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.163'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.163/aviary_v1.0.163_darwin_arm64.tar.gz'
      sha256 'e319fbc84bde302fce4fe607a10faab67d62a037cba2e1b61d9e09cdb8204fe9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.163/aviary_v1.0.163_darwin_amd64.tar.gz'
      sha256 'a75cef1e4d019ac2d2cd97fd3b0ff377462339c52ac6ed4ffb48b8ce46f9e6de'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.163/aviary_v1.0.163_linux_arm64.tar.gz'
      sha256 'db7ccd8235a014547a5bd3da83c31ed903919ea6e67e7be4a075da4a7f26399a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.163/aviary_v1.0.163_linux_amd64.tar.gz'
      sha256 'fcb8841025f916b86a5a62d78a761e27d72983364984a41a0f2b8c6ed0eb9736'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
