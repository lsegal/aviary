# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.56'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.56/aviary_v1.0.56_darwin_arm64.tar.gz'
      sha256 '7c4ccfee549f05193854bf731a957e3bbba6a3b9ab13bff8934aa3f7e1d6fe0c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.56/aviary_v1.0.56_darwin_amd64.tar.gz'
      sha256 '6b2d50e4a2e9b07bf159a0e66dc19bc52db48df6f05a8969fda5ab4ef4fb247c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.56/aviary_v1.0.56_linux_arm64.tar.gz'
      sha256 'dae03bcf33e546ae79d2eef1181bd96076306d3f51393766d1adc252f70de637'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.56/aviary_v1.0.56_linux_amd64.tar.gz'
      sha256 '31e6835ce3194a81ed11ed80a2ce7ffbd69dc391113494920f2e718c4552808c'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
