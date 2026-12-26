# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.325'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.325/aviary_v1.0.325_darwin_arm64.tar.gz'
      sha256 '41428e63d8e64411d6d4ac009ab6d73655240f17d89bd07588864f23b5a32e65'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.325/aviary_v1.0.325_darwin_amd64.tar.gz'
      sha256 '9cfbab61d3acae5b5506cc7ab7804764668fb1f2af1afa8a56693722b0067b10'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.325/aviary_v1.0.325_linux_arm64.tar.gz'
      sha256 '282657c6fea26f91ef81e2f40490290006efc97b9fe510c8ef1843202672d736'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.325/aviary_v1.0.325_linux_amd64.tar.gz'
      sha256 '65765b443bd91541a7f169bd557a5526c8149085f34cc04560c3c2abb1f74b47'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
