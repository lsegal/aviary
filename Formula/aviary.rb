# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.146'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.146/aviary_v1.0.146_darwin_arm64.tar.gz'
      sha256 'df11b3a22c06da818b64fb3690eafcb637723169e8aa3aceaafe03697b83dbae'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.146/aviary_v1.0.146_darwin_amd64.tar.gz'
      sha256 '8f05e20b79f69edfe9c37795f6085659324f8204c5ec5f9f1b303bac51e55bbb'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.146/aviary_v1.0.146_linux_arm64.tar.gz'
      sha256 'db1aa10deee669421a9577ab30ef255b10f8d58763a66c3166ec01d8e1c5c697'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.146/aviary_v1.0.146_linux_amd64.tar.gz'
      sha256 '935b69aa1ed148e9cfee8c350ef6a06d501db2546f9b036809fcd882010f5173'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
