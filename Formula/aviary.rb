# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.210'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.210/aviary_v1.0.210_darwin_arm64.tar.gz'
      sha256 'fbb2264366d26f1cbab754125ef912df6be294a0bac1f410a07eb4e015711180'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.210/aviary_v1.0.210_darwin_amd64.tar.gz'
      sha256 'a877dd024145450d31eea2d565b4e4f4a4b9b985e3e97d68d32d579249af6055'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.210/aviary_v1.0.210_linux_arm64.tar.gz'
      sha256 '9f7aeab9724ea75ece02fa1de67a9df9988abc01d8cb40764f47319dfaa6ef11'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.210/aviary_v1.0.210_linux_amd64.tar.gz'
      sha256 '225905841696d2172b635525934b8f31ef23160ef69430a3b670c3cbc4d2ad80'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
