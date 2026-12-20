# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.252'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.252/aviary_v1.0.252_darwin_arm64.tar.gz'
      sha256 'ecf681d8fcb6c03b069316d12efe5d7bbc5c35f575bf0abaa70250cb325a99c2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.252/aviary_v1.0.252_darwin_amd64.tar.gz'
      sha256 '8392469c1eb768280d918a40ddcf4e4b7000126b0fe48f27e7831ae356a0046c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.252/aviary_v1.0.252_linux_arm64.tar.gz'
      sha256 '3ecc87b1f2773e4dbf8db12d4228c33aeb69fe3d0706ab1c24779903be63ee01'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.252/aviary_v1.0.252_linux_amd64.tar.gz'
      sha256 '7ddd3638b04809cce27ecbf32b7c42c0ceffe07136fd083a208bc9a6ab44f271'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
