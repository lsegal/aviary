# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.117'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.117/aviary_v1.0.117_darwin_arm64.tar.gz'
      sha256 'f7e4751d7fa3efa205c5b368c433d6b02dc6e898e4f0bb15524119de0b3f3e2f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.117/aviary_v1.0.117_darwin_amd64.tar.gz'
      sha256 '04f4ad48931d8df15fd4ff31e5f716b1f6a9baaeb12235eafb8d064784b7f361'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.117/aviary_v1.0.117_linux_arm64.tar.gz'
      sha256 '572a1027cd837a00ba21fbc71be7796a12ebd94a3f8786bbf906d4d25a8c8235'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.117/aviary_v1.0.117_linux_amd64.tar.gz'
      sha256 '14e17f95ec070d69a17163422594b71efa3139db3e548b239d82f04f80efd350'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
