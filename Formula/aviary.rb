# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.92'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.92/aviary_v1.0.92_darwin_arm64.tar.gz'
      sha256 '31d7cf00fb362c6f085806eabea62f6e7feaa8049314c5a8790a4ff300fe452f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.92/aviary_v1.0.92_darwin_amd64.tar.gz'
      sha256 '2c9b34775d454b3aac6518b37cd0009884526aeffb26aa8c0cdbdd0141b636fc'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.92/aviary_v1.0.92_linux_arm64.tar.gz'
      sha256 'd726fe88ed6780176a9864e384e2be9c033177ab41958a1ed59cb5f9e3909546'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.92/aviary_v1.0.92_linux_amd64.tar.gz'
      sha256 'ffb0a7fd9d0e87cf5589c0a3943ddd3add984570af14babf102631d9d9e43a2b'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
