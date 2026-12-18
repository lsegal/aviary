# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.216'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.216/aviary_v1.0.216_darwin_arm64.tar.gz'
      sha256 'd854b6495e0ba2a9d328850275cdc23227b7db381f0d75c11d9f54d2e8ce095d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.216/aviary_v1.0.216_darwin_amd64.tar.gz'
      sha256 '0df43ec5e8af712f92fbc54a08683dce82df5bafee59579ac523e62db5032ae9'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.216/aviary_v1.0.216_linux_arm64.tar.gz'
      sha256 '037e2574dd1fb2d0320c462582a73a0486889afda745db7e87b0619f9ba381fd'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.216/aviary_v1.0.216_linux_amd64.tar.gz'
      sha256 'edcc6e66951b44bd74958ab940faa6699a9578bd14ad2ea08385c1e7a97c5782'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
