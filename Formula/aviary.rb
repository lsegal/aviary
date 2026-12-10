# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.140'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.140/aviary_v1.0.140_darwin_arm64.tar.gz'
      sha256 '2bd039b9ae68a01ef9a080fb251bf987cc72b1d43bf8f1c2f43d3186d3c80ef0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.140/aviary_v1.0.140_darwin_amd64.tar.gz'
      sha256 '2c96a4f52de7fe1beeb59f8ec517841b827cdcda11de7b0254d095bc9edc27ef'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.140/aviary_v1.0.140_linux_arm64.tar.gz'
      sha256 'e346196e4a2bb086c1a2c1ee69df76543b2751150c5a2b470d769fdb3f6310bd'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.140/aviary_v1.0.140_linux_amd64.tar.gz'
      sha256 '727b32c93d67069b2865c30800498e6e29cfee545ff845b13be62285bee41617'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
