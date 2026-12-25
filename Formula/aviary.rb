# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.298'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.298/aviary_v1.0.298_darwin_arm64.tar.gz'
      sha256 '738bff8f3ba26941d9a730f37564ba10582cc7ed2b60bbd75f3ab45a11daf4ac'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.298/aviary_v1.0.298_darwin_amd64.tar.gz'
      sha256 '17b850e696b938614175e02efc8e165713b60d9f0b5e01c4efa06c8b0aad7545'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.298/aviary_v1.0.298_linux_arm64.tar.gz'
      sha256 '9d1b65b682facde337c4191618cf670c66e10470a9e7b20b623a8de6d985ad39'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.298/aviary_v1.0.298_linux_amd64.tar.gz'
      sha256 'd2c26c87119b59bff5be6332566f0de90259cd053d24597d76473864a94c67d8'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
