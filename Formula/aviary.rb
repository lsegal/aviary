# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.188'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.188/aviary_v1.0.188_darwin_arm64.tar.gz'
      sha256 '669fe087d7bd7cb73f573279bf72f0731ae302858c646588fc0be4acd6389972'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.188/aviary_v1.0.188_darwin_amd64.tar.gz'
      sha256 '0393472f665643b568c3b1560e2ba82abdd0ce9a8ca49e73ea48bd986f0426f4'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.188/aviary_v1.0.188_linux_arm64.tar.gz'
      sha256 '6f97a7fdca58420a0bacf192d9895df5586cb15cec88b1b164cce6f7547b103a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.188/aviary_v1.0.188_linux_amd64.tar.gz'
      sha256 '519eedbace2163647d09cf585e361c036887448bb471731e32e15744a87dffd1'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
